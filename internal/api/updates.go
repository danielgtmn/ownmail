package api

import (
	"net/http"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

func (s *Server) updateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/updates", s.getUpdates)
	mux.HandleFunc("POST /api/updates/check", s.checkUpdates)
	mux.HandleFunc("PUT /api/updates/settings", s.putUpdateSettings)
	mux.HandleFunc("POST /api/updates", s.startUpdate)
}

func (s *Server) getUpdates(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.Updates(r.Context(), actorOf(r))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) checkUpdates(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.CheckForUpdates(r.Context(), actorOf(r))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) putUpdateSettings(w http.ResponseWriter, r *http.Request) {
	// A field that is missing (or null) stays unchanged; "" removes the
	// hook's address or token.
	var body struct {
		Check     *bool   `json:"check"`
		Method    *string `json:"method"`
		HookURL   *string `json:"hook_url"`
		HookToken *string `json:"hook_token"`
	}
	if !decodeJSON(w, r, &body, `{"check": true, "method": "hook", "hook_url": "https://coolify.example.com/api/v1/deploy?uuid=…", "hook_token": "…"}`) {
		return
	}
	v, err := s.Control.UpdateUpdateSettings(r.Context(), actorOf(r), control.UpdateSettingsUpdate{
		Check: body.Check, Method: body.Method, HookURL: body.HookURL, HookToken: body.HookToken})
	answer(w, http.StatusOK, v, err)
}

func (s *Server) startUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version string `json:"version"`
	}
	if !decodeJSON(w, r, &body, `{"version": "1.2.3"}`) {
		return
	}
	v, err := s.Control.UpdateNow(r.Context(), actorOf(r), body.Version)
	answer(w, http.StatusAccepted, v, err)
}
