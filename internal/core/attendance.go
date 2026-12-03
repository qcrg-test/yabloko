package core

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

type ParticipationToken struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
}

type phaseClaim struct {
	SessionID int64  `json:"session_id"`
	VersionID int64  `json:"version_id"`
	StepID    string `json:"step_id"`
	Phase     string `json:"phase"`
	ExpiresAt int64  `json:"expires_at"`
}

func (s Store) organizerStep(ctx context.Context, db queryRower, organizer, taskID int64, kind string) (Task, Step, error) {
	task, err := scanTask(db.QueryRowContext(ctx, taskQuery+" WHERE t.id=? AND t.organizer_id=?", taskID, organizer))
	if err != nil {
		return task, Step{}, err
	}
	if task.Status != "PUBLISHED" || task.EndsAt <= s.Now().Unix() {
		return task, Step{}, ErrConflict
	}
	for _, step := range task.Steps {
		if step.Type == kind {
			return task, step, nil
		}
	}
	return task, Step{}, ErrInvalid
}

func (s Store) IssueCode(ctx context.Context, organizer, taskID int64) (ParticipationToken, error) {
	var token ParticipationToken
	var value [12]byte
	rand.Read(value[:])
	token.Token = base64.RawURLEncoding.EncodeToString(value[:])
	hash := sha256.Sum256([]byte(token.Token))
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		task, step, err := s.organizerStep(ctx, tx, organizer, taskID, "code")
		if err != nil {
			return err
		}
		token.ExpiresAt = min(task.EndsAt, s.Now().Unix()+900)
		_, err = tx.ExecContext(ctx, `INSERT INTO one_time_codes(token_hash,version_id,step_id,expires_at)
			VALUES (?,?,?,?)`, hash[:], task.VersionID, step.ID, token.ExpiresAt)
		return err
	})
	return token, err
}

func (s Store) ConsumeCode(ctx context.Context, resident, id int64, stepID, code string) (p Participation, err error) {
	if len(code) != 16 {
		return p, ErrInvalid
	}
	hash := sha256.Sum256([]byte(code))
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		p, err = scanParticipation(tx.QueryRowContext(ctx, participationQuery+" WHERE p.id=? AND p.resident_id=?", id, resident))
		if err != nil {
			return err
		}
		if p.Status != "IN_PROGRESS" {
			return ErrConflict
		}
		step, err := s.step(ctx, tx, p, "code")
		if err != nil {
			return err
		}
		if step.ID != stepID {
			return ErrInvalid
		}
		now := s.Now().Unix()
		result, err := tx.ExecContext(ctx, `UPDATE one_time_codes SET consumed_by=?, consumed_at=?
			WHERE token_hash=? AND version_id=? AND step_id=? AND expires_at>? AND consumed_by IS NULL`,
			id, now, hash[:], p.VersionID, stepID, now)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return ErrConflict
		}
		return s.completeStep(ctx, tx, &p, step.ID, `{"verification":"one_time_code"}`)
	})
	return p, err
}

func (s Store) SetPhase(ctx context.Context, organizer, taskID int64, phase, action string) error {
	if (phase != "check_in" && phase != "check_out") || (action != "open" && action != "close") {
		return ErrInvalid
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		task, step, err := s.organizerStep(ctx, tx, organizer, taskID, "attendance")
		if err != nil {
			return err
		}
		now := s.Now().Unix()
		if now < task.StartsAt {
			return ErrConflict
		}
		var active string
		err = tx.QueryRowContext(ctx, `SELECT phase FROM attendance_sessions
			WHERE version_id=? AND step_id=? AND closed_at IS NULL`, task.VersionID, step.ID).Scan(&active)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if action == "close" {
			if active != phase {
				return ErrConflict
			}
			_, err = tx.ExecContext(ctx, `UPDATE attendance_sessions SET closed_at=?
				WHERE version_id=? AND step_id=? AND phase=? AND closed_at IS NULL`, now, task.VersionID, step.ID, phase)
			return err
		}
		if active == phase {
			return nil
		}
		if active != "" {
			return ErrConflict
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO attendance_sessions(version_id,step_id,phase,opened_at)
			VALUES (?,?,?,?)`, task.VersionID, step.ID, phase, now)
		return err
	})
}

func (s Store) AttendanceToken(ctx context.Context, organizer, taskID int64) (ParticipationToken, error) {
	var token ParticipationToken
	if len(s.QRSecret) < 32 {
		return token, ErrConflict
	}
	task, step, err := s.organizerStep(ctx, s.DB, organizer, taskID, "attendance")
	if err != nil {
		return token, err
	}
	claim := phaseClaim{VersionID: task.VersionID, StepID: step.ID, ExpiresAt: min(task.EndsAt, (s.Now().Unix()/30+1)*30)}
	err = s.DB.QueryRowContext(ctx, `SELECT id,phase FROM attendance_sessions WHERE version_id=? AND step_id=? AND closed_at IS NULL`,
		task.VersionID, step.ID).Scan(&claim.SessionID, &claim.Phase)
	if errors.Is(err, sql.ErrNoRows) {
		return token, ErrConflict
	}
	if err != nil {
		return token, err
	}
	raw, err := json.Marshal(claim)
	if err != nil {
		return token, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	token = ParticipationToken{Token: encoded + "." + base64.RawURLEncoding.EncodeToString(s.signAttendance(encoded)), ExpiresAt: claim.ExpiresAt}
	return token, nil
}

func (s Store) signAttendance(payload string) []byte {
	mac := hmac.New(sha256.New, s.QRSecret)
	mac.Write([]byte(payload))
	return mac.Sum(nil)
}

func (s Store) attendanceClaim(token string) (phaseClaim, error) {
	var claim phaseClaim
	if len(token) > 512 || len(s.QRSecret) < 32 {
		return claim, ErrInvalid
	}
	payload, signature, ok := strings.Cut(token, ".")
	sig, err := base64.RawURLEncoding.DecodeString(signature)
	if !ok || err != nil || !hmac.Equal(sig, s.signAttendance(payload)) {
		return claim, ErrInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(raw, &claim) != nil {
		return claim, ErrInvalid
	}
	return claim, nil
}

func (s Store) RecordAttendance(ctx context.Context, resident, id int64, stepID, token string) (p Participation, err error) {
	claim, err := s.attendanceClaim(token)
	if err != nil {
		return p, err
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		p, err = scanParticipation(tx.QueryRowContext(ctx, participationQuery+" WHERE p.id=? AND p.resident_id=?", id, resident))
		if err != nil {
			return err
		}
		now := s.Now().Unix()
		if p.Status != "IN_PROGRESS" || claim.VersionID != p.VersionID || claim.ExpiresAt <= now {
			return ErrConflict
		}
		step, err := s.step(ctx, tx, p, "attendance")
		if err != nil {
			return err
		}
		if step.ID != stepID || step.ID != claim.StepID {
			return ErrInvalid
		}
		var active bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM attendance_sessions
			WHERE id=? AND version_id=? AND step_id=? AND phase=? AND closed_at IS NULL)`,
			claim.SessionID, p.VersionID, step.ID, claim.Phase).Scan(&active)
		if err != nil {
			return err
		}
		if !active {
			return ErrConflict
		}
		if claim.Phase == "check_out" {
			var checkedIn int64
			err := tx.QueryRowContext(ctx, `SELECT occurred_at FROM attendance_events
				WHERE participation_id=? AND step_id=? AND phase='check_in'`, id, step.ID).Scan(&checkedIn)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
			if now-checkedIn < step.MinimumSeconds {
				return ErrConflict
			}
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO attendance_events(participation_id,session_id,step_id,phase,occurred_at)
			VALUES (?,?,?,?,?) ON CONFLICT(participation_id,step_id,phase) DO NOTHING`, id, claim.SessionID, step.ID, claim.Phase, now)
		if err != nil {
			return err
		}
		count, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return ErrConflict
		}
		p.AttendancePhase = claim.Phase
		if claim.Phase == "check_out" {
			return s.completeStep(ctx, tx, &p, step.ID, `{"verification":"qr_attendance"}`)
		}
		return nil
	})
	return p, err
}
