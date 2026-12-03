package api

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/qcrg-test/yabloko/internal/core"
)

func (s server) notificationRoutes(r chi.Router) {
	r.Get("/me/notifications", s.require("resident", func(w http.ResponseWriter, r *http.Request, a core.Account) {
		var before int64
		if cursor := r.URL.Query().Get("before"); cursor != "" {
			var err error
			before, err = strconv.ParseInt(cursor, 10, 64)
			if err != nil || before < 1 {
				respond(w, reply{err: core.ErrInvalid})
				return
			}
		}
		respond(w, values(s.store.Inbox(r.Context(), a.ID, before)))
	}))
	r.Put("/me/notifications/{id}/read", s.require("resident", withID(
		func(r *http.Request, a core.Account, id int64) (map[string]bool, error) {
			err := s.store.ReadNotifications(r.Context(), a.ID, id)
			return map[string]bool{"read": err == nil}, err
		})))
	r.Put("/me/notifications/read-all", s.require("resident", func(w http.ResponseWriter, r *http.Request, a core.Account) {
		err := s.store.ReadNotifications(r.Context(), a.ID, 0)
		respond(w, reply{map[string]bool{"read": err == nil}, err})
	}))
}
