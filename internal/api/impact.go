package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/qcrg-test/yabloko/internal/core"
)

func (s server) impactRoutes(r chi.Router) {
	r.Post("/organizer/tasks/{id}/complete", s.require("organizer", withInput(
		func(r *http.Request, a core.Account, id int64, in struct {
			VersionID int64 `json:"version_id"`
		}) (core.Task, error) {
			return s.store.CompleteTask(r.Context(), a.ID, id, in.VersionID)
		})))
	r.Post("/organizer/tasks/{id}/impact", s.require("organizer", withID(s.publishImpact)))
	r.Get("/impact/{id}", s.require("", withID(func(r *http.Request, a core.Account, id int64) (core.ImpactPost, error) {
		return s.store.ImpactPost(r.Context(), a.ID, id)
	})))
	r.Get("/impact", s.require("", func(w http.ResponseWriter, r *http.Request, a core.Account) {
		var before int64
		if cursor := r.URL.Query().Get("before"); cursor != "" {
			var err error
			before, err = strconv.ParseInt(cursor, 10, 64)
			if err != nil || before < 1 {
				respond(w, reply{err: core.ErrInvalid})
				return
			}
		}
		respond(w, values(s.store.ImpactFeed(r.Context(), a.ID, core.ImpactFilter{Before: before, Category: r.URL.Query().Get("category"), District: r.URL.Query().Get("district")})))
	}))
	for _, active := range []bool{true, false} {
		method := http.MethodDelete
		if active {
			method = http.MethodPut
		}
		r.Method(method, "/impact/{id}/thanks", s.require("", withID(
			func(r *http.Request, a core.Account, id int64) (core.ImpactReaction, error) {
				return s.store.SetImpactReaction(r.Context(), a.ID, id, active)
			})))
	}
	r.Get("/impact/photos/{id}", s.require("", s.impactPhoto))
}

func (s server) publishImpact(r *http.Request, a core.Account, id int64) (core.ImpactPost, error) {
	var zero core.ImpactPost
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return zero, core.ErrInvalid
	}
	form := r.MultipartForm
	defer form.RemoveAll()
	metadata, files := form.Value["result"], form.File["photos"]
	if len(metadata) != 1 || len(metadata[0]) > 64<<10 || len(form.Value) != 1 ||
		len(files) > core.MaxImpactPhotos || (len(form.File) != 0 && len(files) == 0) || len(form.File) > 1 {
		return zero, core.ErrInvalid
	}
	var input core.ImpactInput
	if err := json.Unmarshal([]byte(metadata[0]), &input); err != nil {
		return zero, core.ErrInvalid
	}
	readers := make([]io.Reader, 0, len(files))
	for _, header := range files {
		if header.Size > core.MaxImpactPhotoBytes {
			return zero, core.ErrInvalid
		}
		file, err := header.Open()
		if err != nil {
			return zero, core.ErrInvalid
		}
		defer file.Close()
		readers = append(readers, file)
	}
	return s.store.PublishImpact(r.Context(), a.ID, id, input, readers)
}

func (s server) impactPhoto(w http.ResponseWriter, r *http.Request, _ core.Account) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		respond(w, reply{err: core.ErrInvalid})
		return
	}
	attachment, file, err := s.store.OpenImpactPhoto(r.Context(), id)
	if err != nil {
		respond(w, reply{err: err})
		return
	}
	defer file.Close()
	serveImage(w, attachment, file)
}
