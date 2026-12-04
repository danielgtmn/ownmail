package api

import (
	"net/http"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

// Programs connected with OAuth (control/oauth.go): the consent page and
// the list of connected programs, for an admin signed in with a password.
// The authorization server itself is OAuthHandler, outside this mux.

func (s *Server) oauthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/connect/requests/{id}", s.oauthRequest)
	mux.HandleFunc("POST /api/connect/requests/{id}", s.decideOAuthRequest)
	mux.HandleFunc("GET /api/connect/programs", s.connectedPrograms)
	mux.HandleFunc("POST /api/connect/programs/disconnect", s.disconnectProgram)
}

func (s *Server) oauthRequest(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.PendingOAuthRequest(r.Context(), actorOf(r), r.PathValue("id"))
	answer(w, http.StatusOK, v, err)
}

// decideOAuthRequest: {"accept": true, "access": "write", "may_forward_outside": false}
// → {"redirect_to": "<the program's address>"}.
func (s *Server) decideOAuthRequest(w http.ResponseWriter, r *http.Request) {
	var body control.OAuthDecision
	if !decodeJSON(w, r, &body, `{"accept": true, "access": "read"}`) {
		return
	}
	to, err := s.Control.DecideOAuthRequest(r.Context(), actorOf(r), r.PathValue("id"), body)
	answer(w, http.StatusOK, map[string]string{"redirect_to": to}, err)
}

func (s *Server) connectedPrograms(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.ConnectedPrograms(r.Context(), actorOf(r))
	answer(w, http.StatusOK, v, err)
}

// disconnectProgram: {"id": "<the program's id>"}; ids may be addresses,
// so they go in the body.
func (s *Server) disconnectProgram(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if !decodeJSON(w, r, &body, `{"id": "…"}`) {
		return
	}
	if err := s.Control.DisconnectProgram(r.Context(), actorOf(r), body.ID); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
