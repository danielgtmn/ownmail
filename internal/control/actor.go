package control

// How an actor authenticated.
const (
	ViaSession = "session"
	ViaSystem  = "system"
)

// Actor is who performs an operation. Front doors get one from
// SessionActor; the zero Actor may do nothing. There is one role: admins
// manage everything. Mailbox owners never act here; they sign in to their
// own mailbox through the mail service's self-service (/account/...).
type Actor struct {
	// UserID is the admin's id; Name their e-mail address.
	UserID string
	Name   string
	// Admin is true for every authenticated actor (kept so the checks read
	// like ownpanel's, where the operations come from).
	Admin bool
	Via   string // "session" | "system"

	sessionID string // hash of the session, to keep it on password change
}

// System is OwnMail itself, e.g. the background loop.
var System = Actor{Name: "system", Admin: true, Via: ViaSystem}

func (a Actor) authenticated() bool {
	switch a.Via {
	case ViaSession:
		return a.UserID != ""
	case ViaSystem:
		return true
	}
	return false
}

// administers: rights over everything; every authenticated actor has them.
func (a Actor) administers() bool { return a.authenticated() && a.Admin }

// label names the actor in the activity log.
func (a Actor) label() string { return a.Name }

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
	if !a.administers() {
		return errorf(Forbidden, "only admins can do this")
	}
	return nil
}

// needAdminRead: reading what only admins see.
func needAdminRead(a Actor) error { return needAdmin(a) }

// needSession: what only a person who signed in with a password may do.
func needSession(a Actor, what string) error {
	if err := needAuth(a); err != nil {
		return err
	}
	if a.Via != ViaSession {
		return errorf(Forbidden, "%s only works when signed in with a password", what)
	}
	return nil
}
