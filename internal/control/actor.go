package control

// How an actor authenticated.
const (
	ViaSession = "session"
	ViaToken   = "token"
	ViaSystem  = "system"
)

// Actor is who performs an operation. Front doors get one from
// SessionActor or TokenActor; the zero Actor may do nothing. There is one
// role: admins manage everything, narrowed only by an access token that
// can only read. Mailbox owners never act here; they sign in to their own
// mailbox through the mail service's self-service (/account/...).
type Actor struct {
	// UserID is the admin's id; Name their e-mail address.
	UserID string
	Name   string
	// Admin is true for every authenticated actor (kept so the checks read
	// like ownpanel's, where the operations come from).
	Admin bool
	// ReadOnly: an access token with access "read"; it may look but not
	// change anything.
	ReadOnly bool
	Via      string // "session" | "token" | "system"

	sessionID string // hash of the session, to keep it on password change
	tokenName string // for the activity log
}

// System is OwnMail itself, e.g. the background loop.
var System = Actor{Name: "system", Admin: true, Via: ViaSystem}

func (a Actor) authenticated() bool {
	switch a.Via {
	case ViaSession, ViaToken:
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
	if a.Via == ViaToken {
		return a.Name + " via token " + a.tokenName
	}
	return a.Name
}

func needAuth(a Actor) error {
	if !a.authenticated() {
		return errorf(Unauthenticated, "please sign in")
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
		return errorf(Forbidden, "only admins can do this")
	}
	return nil
}

var errReadOnly = errorf(Forbidden, "this access token can only read; use one with write access to change anything")

// needAdminRead: reading what only admins see, also with a read-only
// access token.
func needAdminRead(a Actor) error {
	if err := needAuth(a); err != nil {
		return err
	}
	if !a.Admin {
		return errorf(Forbidden, "only admins can do this")
	}
	return nil
}

// needPerson: what an access token may never do, whatever its access:
// anything that sets or reveals a password or app password, or reads or
// fills a whole mailbox (import, export). Programs with a token must not
// get hold of a way to sign in to a mailbox or of its mail.
func needPerson(a Actor, what string) error {
	if err := needAuth(a); err != nil {
		return err
	}
	if a.Via == ViaToken {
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
