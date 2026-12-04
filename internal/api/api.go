package api

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/moderation"
)

const cookieName = "yabloko_session"
const sessionAge = 12 * time.Hour

type server struct {
	store core.Store
	demo  bool
}

type action struct {
	VersionID int64  `json:"version_id"`
	Action    string `json:"action"`
	Reason    string `json:"reason"`
}

func New(store core.Store, demo bool) http.Handler {
	s := server{store: store, demo: demo}
	r := chi.NewRouter()
	health := func(w http.ResponseWriter, r *http.Request) {
		if err := s.store.DB.PingContext(r.Context()); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
	r.Get("/healthz", health)
	r.Head("/healthz", health)
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(sameOrigin)
		s.evidenceRoutes(r)
		s.impactRoutes(r)
		s.notificationRoutes(r)
		if demo {
			r.Get("/demo/accounts", s.accounts)
			r.Post("/session", s.login)
		}
		r.Get("/me", s.require("", func(w http.ResponseWriter, r *http.Request, a core.Account) { write(w, 200, a) }))
		r.Delete("/session", s.require("", s.logout))
		r.Get("/tasks", s.tasks("resident"))
		r.Get("/organizer/tasks", s.tasks("organizer"))
		r.Get("/organizer/tasks/{id}", s.require("organizer", withID(func(r *http.Request, a core.Account, id int64) (core.OrganizerTaskDetail, error) {
			return store.OrganizerTask(r.Context(), a.ID, id)
		})))
		r.Get("/moderation/tasks", s.tasks("moderator"))
		cancel := withInput(func(r *http.Request, a core.Account, id int64, in action) (core.Task, error) {
			return store.CancelTask(r.Context(), a, id, in.VersionID, in.Reason)
		})
		r.Patch("/moderation/tasks/{id}/event", s.require("moderator", withInput(
			func(r *http.Request, a core.Account, id int64, in core.EventUpdate) (core.Task, error) {
				return store.UpdatePublishedEvent(r.Context(), a, id, in)
			})))
		r.Post("/moderation/tasks/{id}/cancel", s.require("moderator", cancel))
		r.Post("/organizer/tasks/{id}/cancel", s.require("organizer", cancel))
		r.Get("/moderation/stats", s.require("moderator", func(w http.ResponseWriter, r *http.Request, _ core.Account) {
			respond(w, values(store.ModerationStats(r.Context())))
		}))
		r.Post("/moderation/tasks/{id}/audit", s.require("moderator", withInput(
			func(r *http.Request, a core.Account, id int64, in action) (core.Task, error) {
				return store.ConfirmAudit(r.Context(), a, id, in.VersionID, in.Reason)
			})))
		r.Get("/moderation/settings", s.require("moderator", func(w http.ResponseWriter, r *http.Request, _ core.Account) {
			respond(w, values(store.ReviewConfig(r.Context())))
		}))
		r.Patch("/moderation/settings", s.require("moderator", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			var in moderation.Configuration
			if decode(w, r, &in) {
				respond(w, values(store.SetReviewConfig(r.Context(), a, in)))
			}
		}))
		r.Patch("/moderation/tasks/{id}/trust", s.require("moderator", withInput(
			func(r *http.Request, a core.Account, id int64, in core.ReferenceTrust) (core.ReferenceTrust, error) {
				return store.SetReferenceTrust(r.Context(), a, id, in)
			})))
		r.Get("/moderation/tasks/{id}/runs", s.require("moderator", withID(func(r *http.Request, _ core.Account, id int64) (core.ReviewRun, error) {
			return store.ReviewRun(r.Context(), id)
		})))
		r.Get("/tasks/{id}", s.require("resident", withID(func(r *http.Request, a core.Account, id int64) (core.Task, error) {
			return store.ResidentTask(r.Context(), a.ID, id)
		})))
		r.Get("/work-types", s.require("", func(w http.ResponseWriter, r *http.Request, _ core.Account) {
			respond(w, values(store.WorkTypes(r.Context())))
		}))
		r.Get("/catalog", s.require("resident", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			filter, err := catalogFilter(r.URL.Query())
			if err != nil {
				respond(w, reply{err: err})
				return
			}
			respond(w, values(store.Catalog(r.Context(), a.ID, filter)))
		}))
		r.Get("/me/calendar", s.require("resident", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			params := r.URL.Query()
			taskFilter, err := taskFilters(params)
			if err != nil {
				respond(w, reply{err: err})
				return
			}
			filter := core.CalendarQuery{Scope: params.Get("scope"), TaskFilters: taskFilter}
			if params.Has("from") || params.Has("to") {
				from, fromErr := strconv.ParseInt(params.Get("from"), 10, 64)
				to, toErr := strconv.ParseInt(params.Get("to"), 10, 64)
				if fromErr != nil || toErr != nil || from < 1 || to <= from {
					respond(w, reply{err: core.ErrInvalid})
					return
				}
				filter.From, filter.To = from, to
			}
			respond(w, values(store.Calendar(r.Context(), a.ID, filter)))
		}))
		r.Post("/tasks", s.require("organizer", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			var in core.TaskInput
			if decode(w, r, &in) {
				respond(w, values(store.SaveTask(r.Context(), a, 0, in)))
			}
		}))
		r.Patch("/tasks/{id}", s.require("organizer", withInput(func(r *http.Request, a core.Account, id int64, in core.TaskInput) (core.Task, error) {
			return store.SaveTask(r.Context(), a, id, in)
		})))
		r.Post("/tasks/{id}/submit", s.require("organizer", withInput(func(r *http.Request, a core.Account, id int64, in struct {
			VersionID int64 `json:"version_id"`
		}) (core.Task, error) {
			return store.SubmitTask(r.Context(), a, id, in.VersionID)
		})))
		r.Post("/moderation/tasks/{id}/decision", s.require("moderator", withInput(func(r *http.Request, a core.Account, id int64, in action) (core.Task, error) {
			return store.DecideTask(r.Context(), a, id, in.VersionID, in.Action, in.Reason)
		})))
		r.Post("/tasks/{id}/participations", s.require("resident", withID(func(r *http.Request, a core.Account, id int64) (core.Participation, error) {
			return residentParticipation(store.Enroll(r.Context(), a.ID, id))
		})))
		r.Get("/me/participations", s.require("resident", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			items, err := store.Participations(r.Context(), a, 0)
			for i := range items {
				items[i], _ = residentParticipation(items[i], nil)
			}
			respond(w, values(items, err))
		}))
		r.Get("/organizer/reports", s.require("organizer", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			respond(w, values(store.OrganizerReports(r.Context(), a.ID)))
		}))
		r.Get("/organizer/reports/{id}", s.require("organizer", withID(func(r *http.Request, a core.Account, id int64) (core.OrganizerReport, error) {
			return store.OrganizerReport(r.Context(), a.ID, id)
		})))
		r.Get("/organizer/reports/{id}/verification", s.require("organizer", withID(func(r *http.Request, a core.Account, id int64) (core.ReportAudit, error) {
			return store.OrganizerReportAudit(r.Context(), a.ID, id)
		})))
		r.Get("/organizer/participations", s.require("organizer", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			respond(w, values(store.Participations(r.Context(), a, 0)))
		}))
		r.Get("/organizer/tasks/{id}/participations", s.require("organizer", withID(func(r *http.Request, a core.Account, id int64) ([]core.Participation, error) {
			return store.Participations(r.Context(), a, id)
		})))
		r.Post("/participations/{id}/report", s.require("resident", withInput(func(r *http.Request, a core.Account, id int64, in struct {
			Text          string  `json:"text"`
			AttachmentIDs []int64 `json:"attachment_ids,omitempty"`
		}) (core.Participation, error) {
			return residentParticipation(store.Report(r.Context(), a.ID, id, in.Text, in.AttachmentIDs))
		})))
		r.Post("/participations/{id}/evidence", s.require("resident", withInput(func(r *http.Request, a core.Account, id int64, in struct {
			Kind          string  `json:"kind"`
			AttachmentIDs []int64 `json:"attachment_ids,omitempty"`
		}) (core.Participation, error) {
			return residentParticipation(store.SubmitEvidence(r.Context(), a.ID, id, in.Kind, in.AttachmentIDs))
		})))
		r.Delete("/attachments/{id}", s.require("resident", withID(func(r *http.Request, a core.Account, id int64) (map[string]bool, error) {
			err := store.DeleteDraftAttachment(r.Context(), a.ID, id)
			return map[string]bool{"deleted": err == nil}, err
		})))
		r.Post("/participations/{id}/survey", s.require("resident", withInput(func(r *http.Request, a core.Account, id int64, in struct {
			Answers map[string]string `json:"answers"`
		}) (core.Participation, error) {
			return residentParticipation(store.Survey(r.Context(), a.ID, id, in.Answers))
		})))
		r.Post("/participations/{id}/review", s.require("organizer", withInput(func(r *http.Request, a core.Account, id int64, in struct {
			action
			ReportID int64 `json:"report_id,omitempty"`
		}) (core.Participation, error) {
			return store.Review(r.Context(), a.ID, id, in.ReportID, in.Action, in.Reason)
		})))
		r.Post("/participations/{id}/exclude", s.require("organizer", withID(func(r *http.Request, a core.Account, id int64) (core.Participation, error) {
			return store.ExitParticipation(r.Context(), a, id)
		})))
		r.Post("/participations/{id}/withdraw", s.require("resident", withID(func(r *http.Request, a core.Account, id int64) (core.Participation, error) {
			return residentParticipation(store.ExitParticipation(r.Context(), a, id))
		})))
		r.Get("/me/contribution", s.require("resident", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			respond(w, values(store.Contribution(r.Context(), a.ID)))
		}))
		r.Get("/districts", s.require("", func(w http.ResponseWriter, r *http.Request, _ core.Account) {
			respond(w, values(store.Districts(r.Context())))
		}))
		r.Get("/leaderboard", s.require("resident", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			period := r.URL.Query().Get("period")
			if period == "" {
				period = "month"
			}
			respond(w, values(store.Leaderboard(r.Context(), a.ID, period)))
		}))
		r.Put("/me/leaderboard", s.require("resident", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			var in struct {
				Enabled *bool `json:"enabled"`
			}
			if !decode(w, r, &in) {
				return
			}
			if in.Enabled == nil {
				respond(w, reply{err: core.ErrInvalid})
				return
			}
			respond(w, values(store.SetLeaderboardProfile(r.Context(), a.ID, *in.Enabled)))
		}))
		r.Get("/me/points/history", s.require("resident", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			var before int64
			if raw := r.URL.Query().Get("before"); raw != "" {
				var err error
				before, err = strconv.ParseInt(raw, 10, 64)
				if err != nil || before < 1 {
					respond(w, reply{err: core.ErrInvalid})
					return
				}
			}
			respond(w, values(store.PointHistory(r.Context(), a.ID, before)))
		}))
		r.Get("/me/points", s.require("resident", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			balance, err := store.Balance(r.Context(), a.ID)
			respond(w, reply{map[string]int64{"balance": balance}, err})
		}))
		r.Get("/rewards", s.require("resident", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			respond(w, values(store.Rewards(r.Context())))
		}))
		r.Get("/me/redemptions", s.require("resident", func(w http.ResponseWriter, r *http.Request, a core.Account) {
			respond(w, values(store.Redemptions(r.Context(), a.ID)))
		}))
		r.Post("/rewards/{id}/redeem", s.require("resident", withInput(func(r *http.Request, a core.Account, id int64, in struct {
			Key string `json:"idempotency_key"`
		}) (core.Redemption, error) {
			return store.Redeem(r.Context(), a.ID, id, in.Key)
		})))
	})
	return r
}

type accountHandler func(http.ResponseWriter, *http.Request, core.Account)

func withID[T any](call func(*http.Request, core.Account, int64) (T, error)) accountHandler {
	return func(w http.ResponseWriter, r *http.Request, a core.Account) {
		id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
		if err != nil || id < 1 {
			problem(w, 400, "invalid_request", "Некорректный идентификатор")
			return
		}
		respond(w, values(call(r, a, id)))
	}
}

func withInput[I, T any](call func(*http.Request, core.Account, int64, I) (T, error)) accountHandler {
	return withID(func(r *http.Request, a core.Account, id int64) (T, error) {
		var in I
		if err := read(r, &in); err != nil {
			var zero T
			return zero, core.ErrInvalid
		}
		return call(r, a, id, in)
	})
}

func (s server) tasks(role string) http.HandlerFunc {
	return s.require(role, func(w http.ResponseWriter, r *http.Request, a core.Account) {
		respond(w, values(s.store.Tasks(r.Context(), a)))
	})
}

func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			origin := r.Header.Get("Origin")
			if origin != "" {
				u, err := url.Parse(origin)
				if err != nil || u.Host != r.Host || (u.Scheme != "https" && u.Scheme != "http") {
					problem(w, 403, "forbidden", "Источник запроса запрещён")
					return
				}
			}
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				problem(w, 403, "forbidden", "Источник запроса запрещён")
				return
			}
			limit := int64(64 << 10)
			if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/v1/participations/") &&
				strings.HasSuffix(r.URL.Path, "/attachments") {
				limit = core.MaxPhotoBytes + (64 << 10)
			} else if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/v1/organizer/tasks/") &&
				strings.HasSuffix(r.URL.Path, "/impact") {
				limit = core.MaxImpactPhotos*core.MaxImpactPhotoBytes + (64 << 10)
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Error("encode HTTP response", "error", err)
	}
}

func problem(w http.ResponseWriter, status int, code, message string) {
	write(w, status, map[string]any{"code": code, "message": message, "details": map[string]any{}})
}

func read(r *http.Request, value any) error {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return core.ErrInvalid
	}
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return err
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return core.ErrInvalid
	}
	return nil
}

func decode(w http.ResponseWriter, r *http.Request, value any) bool {
	if err := read(r, value); err != nil {
		problem(w, 400, "invalid_request", "Проверьте поля запроса")
		return false
	}
	return true
}

type reply struct {
	value any
	err   error
}

func values[T any](value T, err error) reply { return reply{value, err} }

func respond(w http.ResponseWriter, result reply) {
	switch {
	case result.err == nil:
		write(w, 200, result.value)
	case errors.Is(result.err, core.ErrInvalid):
		problem(w, 400, "invalid_request", "Проверьте поля запроса")
	case errors.Is(result.err, core.ErrMissing):
		problem(w, 404, "not_found", "Запись недоступна")
	case errors.Is(result.err, core.ErrConflict):
		problem(w, 409, "conflict", "Операция недоступна в текущем состоянии")
	default:
		slog.Error("request failed", "error", result.err)
		problem(w, 500, "internal_error", "Ошибка сервера")
	}
}

func (s server) require(role string, next accountHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, err := tokenHash(r)
		if err != nil {
			problem(w, 401, "unauthenticated", "Войдите в систему")
			return
		}
		var a core.Account
		err = s.store.DB.QueryRowContext(r.Context(), `SELECT u.id,u.name,u.role,`+core.OrganizationNameSQL+`,COALESCE((SELECT d.name FROM demo_community_accounts c JOIN city_districts d ON d.code=c.district_code WHERE c.user_id=u.id),'')
			FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.expires_at>?`,
			token, s.store.Now().Unix()).Scan(&a.ID, &a.Name, &a.Role, &a.Organization, &a.District)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			problem(w, 401, "unauthenticated", "Войдите в систему")
		case err != nil:
			respond(w, reply{err: err})
		case role != "" && a.Role != role:
			problem(w, 403, "forbidden", "Недостаточно прав")
		default:
			next(w, r, a)
		}
	}
}

func tokenHash(r *http.Request) ([]byte, error) {
	c, err := r.Cookie(cookieName)
	if err != nil || len(c.Value) != 64 {
		return nil, core.ErrInvalid
	}
	hash := sha256.Sum256([]byte(c.Value))
	return hash[:], nil
}

func sessionCookie(w http.ResponseWriter, r *http.Request, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil, MaxAge: maxAge})
}

func (s server) accounts(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.DB.QueryContext(r.Context(), "SELECT u.id,u.name,u.role,"+core.OrganizationNameSQL+",COALESCE((SELECT d.name FROM demo_community_accounts c JOIN city_districts d ON d.code=c.district_code WHERE c.user_id=u.id),'') FROM users u WHERE u.id BETWEEN 1 AND 3 OR id IN (SELECT user_id FROM demo_community_accounts) ORDER BY CASE role WHEN 'resident' THEN 0 WHEN 'organizer' THEN 1 ELSE 2 END,id")
	if err != nil {
		respond(w, reply{err: err})
		return
	}
	defer rows.Close()
	result := make([]core.Account, 0, 3)
	for rows.Next() {
		var a core.Account
		if err := rows.Scan(&a.ID, &a.Name, &a.Role, &a.Organization, &a.District); err != nil {
			respond(w, reply{err: err})
			return
		}
		result = append(result, a)
	}
	respond(w, reply{result, rows.Err()})
}

func (s server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserID int64 `json:"user_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	var a core.Account
	err := s.store.DB.QueryRowContext(r.Context(), "SELECT u.id,u.name,u.role,"+core.OrganizationNameSQL+",COALESCE((SELECT d.name FROM demo_community_accounts c JOIN city_districts d ON d.code=c.district_code WHERE c.user_id=u.id),'') FROM users u WHERE u.id=? AND (u.id BETWEEN 1 AND 3 OR id IN (SELECT user_id FROM demo_community_accounts))", in.UserID).
		Scan(&a.ID, &a.Name, &a.Role, &a.Organization, &a.District)
	if errors.Is(err, sql.ErrNoRows) {
		err = core.ErrMissing
	}
	if err != nil {
		respond(w, reply{err: err})
		return
	}
	var bytes [32]byte
	rand.Read(bytes[:])
	token := hex.EncodeToString(bytes[:])
	hash := sha256.Sum256([]byte(token))
	_, err = s.store.DB.ExecContext(r.Context(), "INSERT INTO sessions(token_hash,user_id,expires_at) VALUES (?,?,?)",
		hash[:], a.ID, s.store.Now().Add(sessionAge).Unix())
	if err == nil {
		sessionCookie(w, r, token, int(sessionAge.Seconds()))
	}
	respond(w, reply{a, err})
}

func (s server) logout(w http.ResponseWriter, r *http.Request, _ core.Account) {
	token, _ := tokenHash(r)
	if _, err := s.store.DB.ExecContext(r.Context(), "DELETE FROM sessions WHERE token_hash=?", token); err != nil {
		respond(w, reply{err: err})
		return
	}
	sessionCookie(w, r, "", -1)
	w.WriteHeader(http.StatusNoContent)
}
