package api

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/qcrg-test/yabloko/internal/core"
	qrcode "github.com/skip2/go-qrcode"
)

type evidenceToken struct {
	StepID string `json:"step_id"`
	Code   string `json:"code,omitempty"`
	Token  string `json:"token,omitempty"`
}

type phaseChange struct {
	Phase  string `json:"phase"`
	Action string `json:"action"`
}

type qrResponse struct {
	core.ParticipationToken
	Image string `json:"qr_image"`
}

func (s server) evidenceRoutes(r chi.Router) {
	r.Post("/organizer/tasks/{id}/codes", s.require("organizer", withID(
		func(r *http.Request, a core.Account, id int64) (core.ParticipationToken, error) {
			return s.store.IssueCode(r.Context(), a.ID, id)
		})))
	r.Post("/organizer/tasks/{id}/attendance/phase", s.require("organizer", withInput(
		func(r *http.Request, a core.Account, id int64, in phaseChange) (phaseChange, error) {
			return in, s.store.SetPhase(r.Context(), a.ID, id, in.Phase, in.Action)
		})))
	r.Get("/organizer/tasks/{id}/attendance/qr", s.require("organizer", withID(s.attendanceQR)))
	r.Post("/participations/{id}/code", s.require("resident", withInput(
		func(r *http.Request, a core.Account, id int64, in evidenceToken) (core.Participation, error) {
			return residentParticipation(s.store.ConsumeCode(r.Context(), a.ID, id, in.StepID, in.Code))
		})))
	r.Post("/participations/{id}/attendance", s.require("resident", withInput(
		func(r *http.Request, a core.Account, id int64, in evidenceToken) (core.Participation, error) {
			return residentParticipation(s.store.RecordAttendance(r.Context(), a.ID, id, in.StepID, in.Token))
		})))
	r.Post("/participations/{id}/attachments", s.require("resident", withID(
		func(r *http.Request, a core.Account, id int64) (core.Attachment, error) {
			multipart, err := r.MultipartReader()
			if err != nil {
				return core.Attachment{}, core.ErrInvalid
			}
			part, err := multipart.NextPart()
			if err != nil || part.FormName() != "file" || part.FileName() == "" {
				return core.Attachment{}, core.ErrInvalid
			}
			defer part.Close()
			return s.store.AddAttachment(r.Context(), a.ID, id, part)
		})))
	r.Get("/attachments/{id}", s.require("", s.download))
}

func (s server) attendanceQR(r *http.Request, a core.Account, id int64) (qrResponse, error) {
	token, err := s.store.AttendanceToken(r.Context(), a.ID, id)
	if err != nil {
		return qrResponse{}, err
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	deepLink := url.URL{Scheme: scheme, Host: r.Host, Path: "/", Fragment: url.Values{
		"task": {strconv.FormatInt(id, 10)}, "attendance": {token.Token},
	}.Encode()}
	png, err := qrcode.Encode(deepLink.String(), qrcode.Medium, 256)
	if err != nil {
		return qrResponse{}, err
	}
	return qrResponse{ParticipationToken: token, Image: "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)}, nil
}

func (s server) download(w http.ResponseWriter, r *http.Request, a core.Account) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		problem(w, 400, "invalid_request", "Некорректный идентификатор")
		return
	}
	attachment, f, err := s.store.OpenAttachment(r.Context(), a, id)
	if err != nil {
		respond(w, reply{err: err})
		return
	}
	defer f.Close()
	serveImage(w, attachment, f)
}

func serveImage(w http.ResponseWriter, attachment core.Attachment, f io.Reader) {
	w.Header().Set("Content-Type", attachment.Type)
	w.Header().Set("Content-Length", strconv.FormatInt(attachment.Bytes, 10))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	io.Copy(w, f)
}
