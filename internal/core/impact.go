package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const MaxImpactPhotos = 3

type ImpactMetric struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
}

type ImpactInput struct {
	VersionID   int64          `json:"version_id"`
	Description string         `json:"description"`
	Gratitude   string         `json:"gratitude"`
	Metrics     []ImpactMetric `json:"metrics"`
}

type ImpactReaction struct {
	Thanks  int64 `json:"thanks"`
	Thanked bool  `json:"thanked"`
}

type ImpactPost struct {
	ImpactInput
	ImpactReaction
	ID           int64   `json:"id"`
	TaskID       int64   `json:"task_id"`
	Title        string  `json:"title"`
	Category     string  `json:"category"`
	Organization string  `json:"organization"`
	District     string  `json:"district,omitempty"`
	CreatedAt    int64   `json:"created_at"`
	Participants int64   `json:"participants"`
	TimeSeconds  int64   `json:"time_seconds"`
	PhotoIDs     []int64 `json:"photo_ids"`
	Demo         bool    `json:"demo,omitempty"`
}

type ImpactSummary struct {
	Posts        int64 `json:"posts"`
	Participants int64 `json:"participants"`
	TimeSeconds  int64 `json:"time_seconds"`
}

type ImpactPage struct {
	Posts      []ImpactPost  `json:"posts"`
	NextBefore int64         `json:"next_before,omitempty"`
	Summary    ImpactSummary `json:"summary"`
	Categories []string      `json:"categories"`
}

type ImpactFilter struct {
	Category string
	District string
	Before   int64
}

func (s Store) CompleteTask(ctx context.Context, organizer, taskID, versionID int64) (task Task, err error) {
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		task, err = scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=? AND t.organizer_id=?", taskID, organizer))
		if err != nil {
			return err
		}
		now := s.Now().Unix()
		if task.VersionID != versionID || task.Status != "PUBLISHED" || max(task.EndsAt, task.ReportDueAt) > now {
			return ErrConflict
		}
		var pending bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM participations
			WHERE task_id=? AND status='PENDING_REVIEW'
			AND NOT EXISTS (SELECT 1 FROM participation_exits x WHERE x.participation_id=participations.id))`, taskID).Scan(&pending); err != nil {
			return err
		}
		if pending {
			return ErrConflict
		}
		if _, err := tx.ExecContext(ctx, "UPDATE attendance_sessions SET closed_at=? WHERE version_id=? AND closed_at IS NULL",
			now, versionID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE tasks SET status='COMPLETED' WHERE id=?", taskID); err != nil {
			return err
		}
		task.Status = "COMPLETED"
		return nil
	})
	return task, err
}

func (s Store) PublishImpact(ctx context.Context, organizer, taskID int64, input ImpactInput, files []io.Reader) (post ImpactPost, err error) {
	if input.VersionID < 1 || !textValid(input.Description, 5000) || !textValid(input.Gratitude, 1000) ||
		len(input.Metrics) < 1 || len(input.Metrics) > 5 || len(files) > MaxImpactPhotos {
		return post, ErrInvalid
	}
	input.Description = strings.TrimSpace(input.Description)
	input.Gratitude = strings.TrimSpace(input.Gratitude)
	for i, metric := range input.Metrics {
		if !textValid(metric.Label, 160) || !textValid(metric.Unit, 64) ||
			math.IsNaN(metric.Value) || math.IsInf(metric.Value, 0) || metric.Value < 0 || metric.Value > 1e9 {
			return post, ErrInvalid
		}
		input.Metrics[i].Label = strings.TrimSpace(metric.Label)
		input.Metrics[i].Unit = strings.TrimSpace(metric.Unit)
	}
	if err := impactPublishable(ctx, s.DB, organizer, taskID, input.VersionID); err != nil {
		return post, err
	}
	metrics, err := json.Marshal(input.Metrics)
	if err != nil {
		return post, err
	}
	photos := make([]storedPhoto, 0, len(files))
	committed := false
	defer func() {
		if !committed {
			for _, photo := range photos {
				os.Remove(filepath.Join(s.UploadDir, photo.Key))
			}
		}
	}()
	for _, file := range files {
		photo, err := s.savePhoto(file, MaxImpactPhotoBytes)
		if err != nil {
			return post, err
		}
		photos = append(photos, photo)
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		if err := impactPublishable(ctx, tx, organizer, taskID, input.VersionID); err != nil {
			return err
		}
		var id int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO impact_posts(task_id,version_id,description,metrics_json,gratitude,created_at)
			VALUES (?,?,?,?,?,?) RETURNING id`, taskID, input.VersionID, input.Description, string(metrics),
			input.Gratitude, s.Now().Unix()).Scan(&id); err != nil {
			return err
		}
		for _, photo := range photos {
			if _, err := tx.ExecContext(ctx, "INSERT INTO impact_photos(post_id,storage_key,content_type,bytes) VALUES (?,?,?,?)",
				id, photo.Key, photo.Type, photo.Bytes); err != nil {
				return err
			}
		}
		post, err = scanImpact(tx.QueryRowContext(ctx, impactQuery+" WHERE i.id=?", organizer, id))
		return err
	})
	committed = err == nil
	return post, err
}

func impactPublishable(ctx context.Context, db queryRower, organizer, taskID, versionID int64) error {
	var status string
	var current int64
	var published bool
	err := db.QueryRowContext(ctx, `SELECT status,current_version_id,EXISTS(SELECT 1 FROM impact_posts WHERE task_id=t.id)
		FROM tasks t WHERE t.id=? AND t.organizer_id=?`, taskID, organizer).Scan(&status, &current, &published)
	if err != nil {
		return missing(err)
	}
	if status != "COMPLETED" || current != versionID || published {
		return ErrConflict
	}
	return nil
}

const confirmedImpactParticipants = `(SELECT COUNT(*) FROM participations p WHERE p.task_id=t.id AND p.status='REWARDED')`

const impactQuery = `SELECT i.id,i.task_id,i.version_id,v.title,v.category,` + OrganizationNameSQL + `,COALESCE((SELECT name FROM city_districts WHERE code=v.district_code),''),i.description,
	i.metrics_json,i.gratitude,i.created_at,i.demo,
	` + confirmedImpactParticipants + `,
	(SELECT COALESCE(SUM(at.seconds),0) FROM participations p JOIN confirmed_participation_time at ON at.participation_id=p.id
		WHERE p.task_id=i.task_id),
	(SELECT COUNT(*) FROM impact_reactions r WHERE r.post_id=i.id),
	EXISTS (SELECT 1 FROM impact_reactions r WHERE r.post_id=i.id AND r.user_id=?),
	(SELECT json_group_array(id) FROM (SELECT id FROM impact_photos WHERE post_id=i.id ORDER BY id))
	FROM impact_posts i JOIN task_versions v ON v.id=i.version_id JOIN tasks t ON t.id=i.task_id JOIN users u ON u.id=t.organizer_id`

func scanImpact(row scanner) (post ImpactPost, err error) {
	var metrics, photos string
	err = row.Scan(&post.ID, &post.TaskID, &post.VersionID, &post.Title, &post.Category, &post.Organization, &post.District,
		&post.Description, &metrics, &post.Gratitude, &post.CreatedAt, &post.Demo, &post.Participants, &post.TimeSeconds,
		&post.Thanks, &post.Thanked, &photos)
	if err != nil {
		return post, missing(err)
	}
	if err := json.Unmarshal([]byte(metrics), &post.Metrics); err != nil {
		return post, err
	}
	err = json.Unmarshal([]byte(photos), &post.PhotoIDs)
	return post, err
}

func (s Store) ImpactPost(ctx context.Context, userID, postID int64) (ImpactPost, error) {
	return scanImpact(s.DB.QueryRowContext(ctx, impactQuery+" WHERE i.id=?", userID, postID))
}

func (s Store) ImpactFeed(ctx context.Context, userID int64, filter ImpactFilter) (page ImpactPage, err error) {
	const pageSize = 20
	const conditions = `(?='' OR v.category=?) AND (?='' OR v.district_code=?)`
	if len(filter.Category) > 80 || len(filter.District) > 40 {
		return page, ErrInvalid
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, impactQuery+" WHERE "+conditions+`
			AND (?=0 OR (i.created_at,i.id)<(SELECT created_at,id FROM impact_posts WHERE id=?))
			ORDER BY i.created_at DESC,i.id DESC LIMIT ?`,
			userID, filter.Category, filter.Category, filter.District, filter.District, filter.Before, filter.Before, pageSize+1)
		if err != nil {
			return err
		}
		page.Posts, err = collect(rows, scanImpact)
		if err != nil {
			return err
		}
		if len(page.Posts) > pageSize {
			page.Posts = page.Posts[:pageSize]
			page.NextBefore = page.Posts[pageSize-1].ID
		}
		if filter.Before != 0 {
			return nil
		}
		err = tx.QueryRowContext(ctx, `SELECT COUNT(DISTINCT i.id), COUNT(DISTINCT p.resident_id), COALESCE(SUM(at.seconds),0)
			FROM impact_posts i JOIN task_versions v ON v.id=i.version_id
			LEFT JOIN participations p ON p.task_id=i.task_id AND p.status='REWARDED'
			LEFT JOIN confirmed_participation_time at ON at.participation_id=p.id
			WHERE `+conditions, filter.Category, filter.Category, filter.District, filter.District).
			Scan(&page.Summary.Posts, &page.Summary.Participants, &page.Summary.TimeSeconds)
		if err != nil {
			return err
		}
		rows, err = tx.QueryContext(ctx, `SELECT DISTINCT v.category FROM impact_posts i
			JOIN task_versions v ON v.id=i.version_id ORDER BY v.category`)
		if err != nil {
			return err
		}
		page.Categories, err = collect(rows, func(row scanner) (value string, err error) {
			err = row.Scan(&value)
			return value, err
		})
		return err
	})
	return page, err
}

func (s Store) SetImpactReaction(ctx context.Context, userID, postID int64, active bool) (reaction ImpactReaction, err error) {
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM impact_posts WHERE id=?)", postID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrMissing
		}
		var err error
		if active {
			_, err = tx.ExecContext(ctx, "INSERT INTO impact_reactions(post_id,user_id) VALUES (?,?) ON CONFLICT DO NOTHING", postID, userID)
		} else {
			_, err = tx.ExecContext(ctx, "DELETE FROM impact_reactions WHERE post_id=? AND user_id=?", postID, userID)
		}
		if err != nil {
			return err
		}
		reaction.Thanked = active
		return tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM impact_reactions WHERE post_id=?", postID).Scan(&reaction.Thanks)
	})
	return reaction, err
}

func (s Store) OpenImpactPhoto(ctx context.Context, id int64) (Attachment, *os.File, error) {
	var photo Attachment
	var key string
	err := s.DB.QueryRowContext(ctx, "SELECT id,storage_key,content_type,bytes FROM impact_photos WHERE id=?", id).
		Scan(&photo.ID, &key, &photo.Type, &photo.Bytes)
	if err != nil {
		return photo, nil, missing(err)
	}
	f, err := s.openPhoto(key)
	return photo, f, err
}
