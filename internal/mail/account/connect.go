package account

import (
	"errors"
	"net/http"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/oauth"
)

// The texts of oauth's errors, written out so the page's list of codes has them
// (TestServerTexts checks they are the same).
const (
	msgRequestGone        = "This connection request has expired. Start connecting again from the program."
	msgProgramsNotAllowed = "This mailbox may not be used from AI programs; the people who manage it turned this off."
	msgProgramsMax        = "This mailbox has as many connected programs as it may have. Remove one on your mailbox's page first."
)

// Connecting AI programs by address (G7b): the consent page reads the
// request (no session needed: it shows what is asking before the person
// signs in) and answers it with the mailbox's session; the account page
// lists and removes connected programs.

type programView struct {
	Name         string `json:"name"`
	SelfReported bool   `json:"self_reported"`
	Host         string `json:"host"`
	RedirectHost string `json:"redirect_host"`
}

func (h *Handler) connectRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /account/api/connect/{request}", h.connectRequest)
	mux.HandleFunc("POST /account/api/connect/{request}", h.authed(h.connectDecide))
	mux.HandleFunc("GET /account/api/connected-programs", h.authed(h.connectedPrograms))
	mux.HandleFunc("DELETE /account/api/connected-programs/{id}", h.authed(h.disconnectProgram))
}

func (h *Handler) connectRequest(w http.ResponseWriter, r *http.Request) {
	if h.opts.OAuth == nil {
		writeCoded(w, http.StatusNotFound, "connect_request_gone", msgRequestGone)
		return
	}
	v, ok := h.opts.OAuth.Request(r.PathValue("request"))
	if !ok {
		writeCoded(w, http.StatusNotFound, "connect_request_gone", msgRequestGone)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"program":    programView{Name: v.Name, SelfReported: v.SelfReported, Host: v.Host, RedirectHost: v.RedirectHost},
		"expires_at": v.Expires.UTC(),
	})
}

func (h *Handler) connectDecide(w http.ResponseWriter, r *http.Request, s *session) {
	var in struct {
		Accept bool     `json:"accept"`
		Rights []string `json:"rights"`
	}
	if !decode(w, r, &in) {
		return
	}
	rights, ok := oauth.ParseRights(in.Rights)
	if !ok {
		writeCoded(w, http.StatusBadRequest, "program_rights_needed", "Choose what the program may do.")
		return
	}
	if h.opts.OAuth == nil {
		writeCoded(w, http.StatusNotFound, "connect_request_gone", msgRequestGone)
		return
	}
	to, err := h.opts.OAuth.Decide(r.Context(), r.PathValue("request"), &s.mailbox, in.Accept, rights)
	switch {
	case errors.Is(err, oauth.ErrRequestGone):
		writeCoded(w, http.StatusNotFound, "connect_request_gone", msgRequestGone)
	case errors.Is(err, oauth.ErrNotAllowed):
		writeCoded(w, http.StatusForbidden, "programs_not_allowed", msgProgramsNotAllowed)
	case errors.Is(err, oauth.ErrTooMany):
		writeCoded(w, http.StatusConflict, "programs_max", msgProgramsMax)
	case err != nil:
		h.fail(w, err)
	default:
		writeJSON(w, http.StatusOK, map[string]string{"redirect_to": to})
	}
}

type connectedView struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	SelfReported bool       `json:"self_reported"`
	Host         string     `json:"host"`
	Rights       []string   `json:"rights"`
	CreatedAt    time.Time  `json:"created_at"`
	LastUsedAt   *time.Time `json:"last_used_at"`
}

func (h *Handler) connectedPrograms(w http.ResponseWriter, r *http.Request, s *session) {
	out := []connectedView{}
	if h.opts.OAuth != nil {
		list, err := h.opts.OAuth.Connections(r.Context(), s.mailbox.StorageID)
		if err != nil {
			h.fail(w, err)
			return
		}
		for _, c := range list {
			v := connectedView{ID: c.ID, Name: c.Name, SelfReported: c.SelfReported, Host: c.Host, Rights: c.Rights.Names(),
				CreatedAt: c.Created.UTC()}
			if !c.LastUsed.IsZero() {
				t := c.LastUsed.UTC()
				v.LastUsedAt = &t
			}
			out = append(out, v)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"programs": out})
}

func (h *Handler) disconnectProgram(w http.ResponseWriter, r *http.Request, s *session) {
	ok := false
	if h.opts.OAuth != nil {
		var err error
		if ok, err = h.opts.OAuth.Disconnect(r.Context(), &s.mailbox, r.PathValue("id")); err != nil {
			h.fail(w, err)
			return
		}
	}
	if !ok {
		writeCoded(w, http.StatusNotFound, "program_gone", "This program is not connected (any more).")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
