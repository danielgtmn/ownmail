package control

import (
	"context"
	"slices"

	"github.com/ownlabs-dev/ownmail/internal/store"
)

// How an actor authenticated.
const (
	ViaSession = "session"
	ViaToken   = "token"
	// ViaOAuth: a program connected with OAuth (oauth.go), treated like
	// an access token.
	ViaOAuth  = "oauth"
	ViaSystem = "system"
)

// Actor is who performs an operation. Front doors get one from
// SessionActor or TokenActor; the zero Actor may do nothing. There are two
// roles: admins who manage everything (Admin) and admins who manage only
// some domains (Admin false, the domains in domains). An access token acts as its admin, narrowed to
// reading with access "read". Mailbox owners never act here; they sign in
// to their own mailbox through the mail service's self-service
// (/account/...).
type Actor struct {
	// UserID is the admin's id; Name their e-mail address.
	UserID string
	Name   string
	// Admin: the actor manages everything. False for an admin who manages
	// only some domains: they see and change those domains with their
	// mailboxes and aliases and nothing of the server itself.
	Admin bool
	// ReadOnly: an access token with access "read"; it may look but not
	// change anything.
	ReadOnly bool
	Via      string // "session" | "token" | "system"

	sessionID string // hash of the session, to keep it on password change
	tokenName string // for the activity log
	// noOutsideForwarding: a token that may not point forwarding or
	// aliases at addresses outside this server's domains.
	noOutsideForwarding bool
	// domains are the mail domains an actor without Admin manages.
	domains []string
}

// seesDomain: the actor may see and manage the mail domain d with its
// mailboxes and aliases. Everything else answers "not found".
func (a Actor) seesDomain(d string) bool {
	return a.authenticated() && (a.Admin || slices.Contains(a.domains, d))
}

// adminActor is the actor of admin ad signed in through via; an admin
// limited to some domains gets them loaded.
func (s *Service) adminActor(ctx context.Context, ad store.Admin, via string) (Actor, error) {
	a := Actor{UserID: ad.ID, Name: ad.Email, Admin: !ad.DomainsOnly, Via: via}
	if ad.DomainsOnly {
		m, err := s.store.AdminDomains(ctx, ad.ID)
		if err != nil {
			return Actor{}, storeError(err)
		}
		a.domains = m[ad.ID]
	}
	return a, nil
}

// System is OwnMail itself, e.g. the background loop.
var System = Actor{Name: "system", Admin: true, Via: ViaSystem}

func (a Actor) authenticated() bool {
	switch a.Via {
	case ViaSession, ViaToken, ViaOAuth:
		return a.UserID != ""
	case ViaSystem:
		return true
	}
	return false
}

// administers: rights to change everything; every authenticated actor has
// them except one with a read-only access token.
func (a Actor) administers() bool { return a.authenticated() && a.Admin && !a.ReadOnly }

// label names the actor in the activity log.
func (a Actor) label() string {
	switch a.Via {
	case ViaToken:
		return a.Name + " via token " + a.tokenName
	case ViaOAuth:
		return a.Name + " via program " + a.tokenName
	}
	return a.Name
}

func needAuth(a Actor) error {
	if !a.authenticated() {
		return coded(Unauthenticated, "sign_in_needed", "please sign in")
	}
	return nil
}

func needAdmin(a Actor) error {
	if err := needAuth(a); err != nil {
		return err
	}
	if a.ReadOnly {
		return errReadOnly
	}
	if !a.administers() {
		return errWholeServer
	}
	return nil
}

var errReadOnly = coded(Forbidden, "token_read_only", "this access token can only read; use one with write access to change anything")

// needAdminRead: reading what only admins who manage everything see,
// also with a read-only access token.
func needAdminRead(a Actor) error {
	if err := needAuth(a); err != nil {
		return err
	}
	if !a.Admin {
		return errWholeServer
	}
	return nil
}

var errWholeServer = coded(Forbidden, "whole_server_only", "only administrators who manage the whole server can do this")

// needPerson: what an access token may never do, whatever its access:
// anything that sets or reveals a password or app password, or reads or
// fills a whole mailbox (import, export). Programs with a token must not
// get hold of a way to sign in to a mailbox or of its mail.
func needPerson(a Actor, what string) error {
	if err := needAuth(a); err != nil {
		return err
	}
	if a.Via == ViaToken || a.Via == ViaOAuth {
		return errorf(Forbidden, "%s only works for an administrator signed in with a password, not with an access token", what)
	}
	return nil
}

// needSession: what only a person who signed in with a password may do.
func needSession(a Actor, what string) error {
	if err := needAuth(a); err != nil {
		return err
	}
	if a.Via != ViaSession {
		return errorf(Forbidden, "%s only works when signed in with a password, not with an access token", what)
	}
	return nil
}
