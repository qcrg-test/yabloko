package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

type WorkType struct {
	ID       int64  `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Order    int    `json:"order"`
}

const occupiedSeats = `(SELECT COUNT(*) FROM participations seats
	WHERE seats.task_id=t.id AND seats.status<>'REJECTED' AND
	(seats.status='REWARDED' OR NOT EXISTS (SELECT 1 FROM participation_exits x WHERE x.participation_id=seats.id)))`

const workTypeJSON = `(SELECT json_group_array(json_object('id',id,'code',code,'name',name,'category',category,'order',display_order))
	FROM (SELECT w.id,w.code,w.name,w.category,w.display_order FROM task_work_types m JOIN work_types w ON w.id=m.work_type_id
	WHERE m.version_id=v.id ORDER BY w.display_order,w.id))`

func (s Store) WorkTypes(ctx context.Context) ([]WorkType, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,code,name,category,display_order FROM work_types WHERE active=1
		ORDER BY category,display_order,id`)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (item WorkType, err error) {
		err = row.Scan(&item.ID, &item.Code, &item.Name, &item.Category, &item.Order)
		return item, err
	})
}

func compatibleWorkTypes(ctx context.Context, tx *sql.Tx, category string, ids []int64) (bool, error) {
	if len(ids) > 20 {
		return false, nil
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return false, err
	}
	var count int
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM work_types WHERE active=1 AND category=?
		AND id IN (SELECT value FROM json_each(?))`, category, string(raw)).Scan(&count)
	return count == len(ids), err
}

func setWorkTypes(ctx context.Context, tx *sql.Tx, version int64, category string, ids []int64) error {
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, "INSERT INTO task_work_types(version_id,work_type_id,category) VALUES (?,?,?)", version, id, category); err != nil {
			return err
		}
	}
	return nil
}

type CatalogFilter struct {
	TaskFilters
	Text, District                 string
	OnlyFree, NotEnrolled          bool
	From, To, MinPoints, MaxPoints int64
}

type TaskFilters struct {
	Category  string
	WorkTypes []int64
}

func (filter TaskFilters) apply(query string, args []any) (string, []any) {
	if filter.Category != "" {
		query += " AND v.category=?"
		args = append(args, filter.Category)
	}
	if len(filter.WorkTypes) > 0 {
		raw, _ := json.Marshal(filter.WorkTypes) // int64 values always marshal
		query += ` AND EXISTS (SELECT 1 FROM task_work_types f WHERE f.version_id=v.id
			AND f.work_type_id IN (SELECT value FROM json_each(?)))`
		args = append(args, string(raw))
	}
	return query, args
}

func (s Store) Catalog(ctx context.Context, resident int64, filter CatalogFilter) ([]Task, error) {
	query, args := filter.TaskFilters.apply(taskQuery+" WHERE t.status='PUBLISHED'", nil)
	if text := strings.TrimSpace(filter.Text); text != "" {
		query += " AND instr(civic_lower(v.title||' '||v.description),?)>0"
		args = append(args, strings.ToLower(text))
	}
	if filter.District != "" {
		query += " AND v.district_code=?"
		args = append(args, filter.District)
	}
	if filter.OnlyFree {
		query += " AND (" + publiclyAvailable + ") AND (v.capacity=0 OR " + occupiedSeats + "<v.capacity)"
		args = append(args, s.Now().Unix())
	}
	if filter.NotEnrolled {
		query += " AND NOT EXISTS (SELECT 1 FROM participations entry WHERE entry.task_id=t.id AND entry.resident_id=?)"
		args = append(args, resident)
	}
	if filter.From > 0 {
		query += " AND v.ends_at>?"
		args = append(args, filter.From)
	}
	if filter.To > 0 {
		query += " AND v.starts_at<?"
		args = append(args, filter.To)
	}
	if filter.MinPoints > 0 {
		query += " AND v.points>=?"
		args = append(args, filter.MinPoints)
	}
	if filter.MaxPoints > 0 {
		query += " AND v.points<=?"
		args = append(args, filter.MaxPoints)
	}
	rows, err := s.DB.QueryContext(ctx, query+" ORDER BY t.id DESC", args...)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanPublicTask)
}
