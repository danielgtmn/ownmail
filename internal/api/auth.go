package api

import (
	"net/http"
	"strconv"

	"github.com/danielgtmn/ownmail/internal/control"
)

func (s *Server) sessionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/setup", s.setupState)
	mux.HandleFunc("POST /api/setup", s.setup)
	mux.HandleFunc("GET /api/session", s.session)
	mux.HandleFunc("POST /api/session", s.signIn)
	mux.HandleFunc("DELETE /api/session", s.signOut)
	mux.HandleFunc("PUT /api/session/password", s.changePassword)
	mux.HandleFunc("GET /api/admins", s.listAdmins)
	mux.HandleFunc("POST /api/admins", s.createAdmin)
	mux.HandleFunc("PUT /api/admins/{id}/access", s.setAdminAccess)
	mux.HandleFunc("DELETE /api/admins/{id}", s.deleteAdmin)
	mux.HandleFunc("GET /api/activity", s.activity)
}

func (s *Server) credentials(r *http.Request, email, password string) control.Credentials {
	return control.Credentials{Email: email, Password: password, ClientIP: s.ClientIP(r), UserAgent: r.UserAgent()}
}

// setupState tells whether the first-run setup is needed.
func (s *Server) setupState(w http.ResponseWriter, r *http.Request) {
	needed, err := s.Control.SetupRequired(r.Context())
	answer(w, http.StatusOK, map[string]bool{"setup_required": needed}, err)
}

// setup creates the first admin with the setup code from the log and
// signs them in.
func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code     string `json:"code"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body, `{"code": "…", "email": "…", "password": "…"}`) {
		return
	}
	a, secret, err := s.Control.Setup(r.Context(), body.Code, s.credentials(r, body.Email, body.Password))
	if err != nil {
		writeFailure(w, err)
		return
	}
	s.setSessionCookie(w, r, secret)
	writeJSON(w, http.StatusCreated, a)
}

// session tells whether setup is needed and who is signed in (admin null:
// nobody).
func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	needed, err := s.Control.SetupRequired(r.Context())
	if err != nil {
		writeFailure(w, err)
		return
	}
	body := struct {
		SetupRequired bool           `json:"setup_required"`
		Admin         *control.Admin `json:"admin"`
	}{SetupRequired: needed}
	if a := actorOf(r); a.Via != "" {
		me, err := s.Control.Me(r.Context(), a)
		if err != nil {
			writeFailure(w, err)
			return
		}
		body.Admin = &me
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body, `{"email": "…", "password": "…"}`) {
		return
	}
	a, secret, err := s.Control.SignIn(r.Context(), s.credentials(r, body.Email, body.Password))
	if err != nil {
		writeFailure(w, err)
		return
	}
	s.setSessionCookie(w, r, secret)
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.sessionCookieName(r)); err == nil {
		if err := s.Control.SignOut(r.Context(), c.Value); err != nil {
			writeFailure(w, err)
			return
		}
	}
	s.clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !decodeJSON(w, r, &body, `{"current": "…", "new": "…"}`) {
		return
	}
	if err := s.Control.ChangePassword(r.Context(), actorOf(r), body.Current, body.New); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listAdmins(w http.ResponseWriter, r *http.Request) {
	v, err := s.Control.Admins(r.Context(), actorOf(r))
	answer(w, http.StatusOK, v, err)
}

// adminAccess is what an admin manages: the whole server (all_domains,
// the default when neither is given) or only the domains.
type adminAccess struct {
	AllDomains *bool    `json:"all_domains"`
	Domains    []string `json:"domains"`
}

func (b adminAccess) access() control.AdminAccess {
	all := b.Domains == nil
	if b.AllDomains != nil {
		all = *b.AllDomains
	}
	return control.AdminAccess{AllDomains: all, Domains: b.Domains}
}

func (s *Server) createAdmin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		adminAccess
	}
	if !decodeJSON(w, r, &body, `{"email": "…", "password": "…", "all_domains": true, "domains": ["…"]}`) {
		return
	}
	v, err := s.Control.CreateAdmin(r.Context(), actorOf(r), body.Email, body.Password, body.access())
	answer(w, http.StatusCreated, v, err)
}

// setAdminAccess changes what another admin manages.
func (s *Server) setAdminAccess(w http.ResponseWriter, r *http.Request) {
	var body adminAccess
	if !decodeJSON(w, r, &body, `{"all_domains": false, "domains": ["…"]}`) {
		return
	}
	v, err := s.Control.SetAdminAccess(r.Context(), actorOf(r), r.PathValue("id"), body.access())
	answer(w, http.StatusOK, v, err)
}

func (s *Server) deleteAdmin(w http.ResponseWriter, r *http.Request) {
	if err := s.Control.DeleteAdmin(r.Context(), actorOf(r), r.PathValue("id")); err != nil {
		writeFailure(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// activity lists the newest entries of the activity log (?limit=, at most
// 500).
func (s *Server) activity(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	v, err := s.Control.Activities(r.Context(), actorOf(r), limit)
	answer(w, http.StatusOK, v, err)
}
