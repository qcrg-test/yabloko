package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
)

const MaxPhotoBytes = 10 << 20
const MaxImpactPhotoBytes = 5 << 20

type Attachment struct {
	ID    int64  `json:"id"`
	Type  string `json:"content_type"`
	Bytes int64  `json:"bytes"`
}

func cleanImage(input io.Reader, limit int64) ([]byte, string, error) {
	raw, err := io.ReadAll(io.LimitReader(input, limit+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(raw)) > limit {
		return nil, "", ErrInvalid
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg") ||
		cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 {
		return nil, "", ErrInvalid
	}
	pixels, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, "", ErrInvalid
	}
	// Preserve the visual orientation before the existing metadata sanitization.
	pixels = orientPhoto(pixels, photoOrientation(raw, format))
	var encoded bytes.Buffer
	switch format {
	case "jpeg":
		err = jpeg.Encode(&encoded, pixels, &jpeg.Options{Quality: 85})
	case "png":
		err = png.Encode(&encoded, pixels)
	}
	if err != nil {
		return nil, "", err
	}
	if int64(encoded.Len()) > limit {
		return nil, "", ErrInvalid
	}
	return encoded.Bytes(), "image/" + format, nil
}

func (s Store) AddAttachment(ctx context.Context, resident, id int64, input io.Reader) (Attachment, error) {
	var attachment Attachment
	if s.UploadDir == "" {
		return attachment, ErrConflict
	}
	if _, err := scanParticipation(s.DB.QueryRowContext(ctx, participationQuery+" WHERE p.id=? AND p.resident_id=?", id, resident)); err != nil {
		return attachment, err
	}
	photo, err := s.savePhoto(input, MaxPhotoBytes)
	if err != nil {
		return attachment, err
	}
	saved := false
	defer func() {
		if !saved {
			os.Remove(filepath.Join(s.UploadDir, photo.Key))
		}
	}()
	attachment.Type, attachment.Bytes = photo.Type, photo.Bytes
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		p, err := scanParticipation(tx.QueryRowContext(ctx, participationQuery+" WHERE p.id=? AND p.resident_id=?", id, resident))
		if err != nil {
			return err
		}
		if p.Status != "IN_PROGRESS" && p.Status != "CHANGES_REQUESTED" {
			return ErrConflict
		}
		if _, err := s.step(ctx, tx, p, "report", "photo"); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM attachments a WHERE participation_id=? AND NOT EXISTS (SELECT 1 FROM report_attachments WHERE attachment_id=a.id)", id).Scan(&count); err != nil {
			return err
		}
		if count >= 12 {
			return ErrConflict
		}
		return tx.QueryRowContext(ctx, `INSERT INTO attachments(participation_id,owner_id,storage_key,content_type,bytes,content_hash)
			VALUES (?,?,?,?,?,?) RETURNING id`, id, resident, photo.Key, photo.Type, photo.Bytes, photo.Hash[:]).Scan(&attachment.ID)
	})
	saved = err == nil
	return attachment, err
}

func (s Store) DeleteDraftAttachment(ctx context.Context, owner, id int64) error {
	var key string
	err := s.DB.QueryRowContext(ctx, `DELETE FROM attachments WHERE id=? AND owner_id=?
		AND NOT EXISTS (SELECT 1 FROM report_attachments WHERE attachment_id=?) RETURNING storage_key`,
		id, owner, id).Scan(&key)
	if err != nil {
		return missing(err)
	}
	if filepath.Base(key) == key && s.UploadDir != "" {
		_ = os.Remove(filepath.Join(s.UploadDir, key))
	}
	return nil
}

func (s Store) OpenAttachment(ctx context.Context, actor Account, id int64) (Attachment, *os.File, error) {
	var attachment Attachment
	var key string
	err := s.DB.QueryRowContext(ctx, `SELECT a.id,a.storage_key,a.content_type,a.bytes FROM attachments a
		JOIN participations p ON p.id=a.participation_id JOIN tasks t ON t.id=p.task_id
		WHERE a.id=? AND ((?='resident' AND a.owner_id=?) OR (?='organizer' AND t.organizer_id=?
			AND EXISTS (SELECT 1 FROM report_attachments WHERE attachment_id=a.id)))`,
		id, actor.Role, actor.ID, actor.Role, actor.ID).Scan(&attachment.ID, &key, &attachment.Type, &attachment.Bytes)
	if err != nil {
		return attachment, nil, missing(err)
	}
	f, err := s.openPhoto(key)
	return attachment, f, err
}

type storedPhoto struct {
	Key   string
	Type  string
	Bytes int64
	Hash  [32]byte
}

func (s Store) savePhoto(input io.Reader, limit int64) (storedPhoto, error) {
	var photo storedPhoto
	if s.UploadDir == "" {
		return photo, ErrConflict
	}
	content, contentType, err := cleanImage(input, limit)
	if err != nil {
		return photo, err
	}
	if err := os.MkdirAll(s.UploadDir, 0700); err != nil {
		return photo, err
	}
	f, err := os.CreateTemp(s.UploadDir, "photo-")
	if err != nil {
		return photo, err
	}
	_, writeErr := f.Write(content)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		os.Remove(f.Name())
		return photo, errors.Join(writeErr, closeErr)
	}
	return storedPhoto{Key: filepath.Base(f.Name()), Type: contentType, Bytes: int64(len(content)), Hash: sha256.Sum256(content)}, nil
}

func (s Store) openPhoto(key string) (*os.File, error) {
	if key == "" || filepath.Base(key) != key || s.UploadDir == "" {
		return nil, ErrMissing
	}
	f, err := os.Open(filepath.Join(s.UploadDir, key))
	if os.IsNotExist(err) {
		return nil, ErrMissing
	}
	return f, err
}
