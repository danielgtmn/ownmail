package api

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

// Access tokens of admins: managed here by an admin signed in with a
// password, and accepted as "Authorization: Bearer oma_..." on every API
// route (and on the MCP endpoint, internal/mcp).

func (s *Server) tokenRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tokens", s.listTokens)
	mux.HandleFunc("POST /api/tokens", s.createToken)
	mux.HandleFunc("DELETE /api/tokens/{id}", s.deleteToken)
}

// bearerActor returns the actor of an "Authorization: Bearer" header, or
// the zero Actor when there is none. A header with a token that does not
// work is answered with 401 here (done true): a program that sends a token
// expects to act with it, never as nobody.
func (s *Server) bearerActor(w http.ResponseWriter, r *http.Request) (actor control.Actor, done bool) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return control.Actor{}, false
	}
	scheme, token, _ := strings.Cut(h, " ")
	token = strings.TrimSpace(token)
	if !strings.EqualFold(scheme, "Bearer") || token == "" {
		w.Header().Set("WWW-Authenticate", `Bearer realm="ownmail"`)
		writeError(w, http.StatusUnauthorized, `send an access token as "Authorization: Bearer `+control.TokenPrefix+`..."`)
		return control.Actor{}, true
	}
	a, err := s.Control.TokenActor(r.Context(), token)
	if err != nil {
		if control.KindOf(err) == control.Unauthenticated {
			w.Header().Set("WWW-Authenticate", `Bearer realm="ownmail", error="invalid_token"`)
			writeError(w, http.StatusUnauthorized, err.Error())
			return control.Actor{}, true
		}
		slog.Error("access token lookup failed", "err", err)
		writeError(w, http.StatusInternalServerError, "something went wrong on the server")
		return control.Actor{}, true
	}
	return a, false
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.Tokens(r.Context(), actorOf(r))
	answer(w, http.StatusOK, v, err)
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name   string `json:"name"`
		Access string `json:"access"`
		// ExpiresInDays: null or 0 means never.
		ExpiresInDays *int `json:"expires_in_days"`
		// MayForwardOutside: forwarding and aliases may lead outside this
		// server's domains (write access only; false when left out).
		MayForwardOutside bool `json:"may_forward_outside"`
	}
	if !decodeJSON(w, r, &body, `{"name": "…", "access": "write", "expires_in_days": 90, "may_forward_outside": false}`) {
		return
	}
	days := 0
	if body.ExpiresInDays != nil {
		days = *body.ExpiresInDays
	}
	v, err := s.Control.CreateToken(r.Context(), actorOf(r), body.Name, body.Access, days, control.TokenOptions{MayForwardOutside: body.MayForwardOutside})
	answer(w, http.StatusCreated, v, err)
}

func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request) {
	if err := s.Control.DeleteToken(r.Context(), actorOf(r), r.PathValue("id")); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
