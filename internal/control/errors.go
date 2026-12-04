package control

import (
	"errors"
	"fmt"

	"github.com/ownlabs-dev/ownmail/internal/store"
	"github.com/ownlabs-dev/ownmail/internal/textcode"
)

// Kind tells callers what went wrong without string matching.
type Kind int

const (
	// Internal is everything that is not the caller's fault (the zero value,
	// so unclassified errors land here).
	Internal Kind = iota
	// NotFound: the thing does not exist, or the actor may not see it.
	NotFound
	// Invalid: bad input (name, domain, archive, password, setup code).
	Invalid
	// Conflict: the request is fine but cannot be done in the current state
	// (nothing to go back to, name taken, last admin).
	Conflict
	// NotSynced: the change is saved, but the mail server could not be updated
	// yet. The background loop keeps retrying.
	NotSynced
	// Forbidden: the actor is known but may not do this.
	Forbidden
	// Unauthenticated: nobody is signed in, or the credentials are wrong.
	Unauthenticated
	// Throttled: too many failed attempts, or an outside service's rate
	// limit was hit; try again later.
	Throttled
	// Unavailable: an outside service (e.g. the DNS provider) could not be
	// reached or failed on its side.
	Unavailable
	// TooLarge: a file or part of one is over the limit.
	TooLarge
	// NoSpace: the server has not enough free disk space for it.
	NoSpace
)

func (k Kind) String() string {
	switch k {
	case NotFound:
		return "not found"
	case Invalid:
		return "invalid"
	case Conflict:
		return "conflict"
	case NotSynced:
		return "not synced"
	case Forbidden:
		return "forbidden"
	case Unauthenticated:
		return "unauthenticated"
	case Throttled:
		return "throttled"
	case Unavailable:
		return "unavailable"
	case TooLarge:
		return "too large"
	case NoSpace:
		return "no space"
	}
	return "internal"
}

// Error is the error type of every Service method.
type Error struct {
	Kind Kind
	// Msg is meant to be shown to people as it is; for Internal errors it may
	// contain details, so front doors should not forward it.
	Msg string
	Err error // underlying cause, if any
	// Code, when set, tells programs what happened independent of Msg
	// (the API answers it as "code"). With Params, a program can put the
	// message into words itself (the web, in the person's language).
	Code string
	// Params are the named values of the message ({domain} in its text).
	Params map[string]string
}

// Error codes (Error.Code).
const (
	// CodeHandWrittenFilters: the mailbox's filters were written in a mail
	// program; the change replaces them only with "replace".
	CodeHandWrittenFilters = "hand_written_filters"
	// CodeNotApplied: answered with every NotSynced error, so programs can
	// tell "saved, the mail server catches up" from an outside service
	// that failed (Unavailable), which shares the HTTP status 502.
	CodeNotApplied = "not_applied"
)

// CodeOf returns the code of err, or "".
func CodeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// ParamsOf returns the named values of err's message, or nil.
func ParamsOf(err error) map[string]string {
	var e *Error
	if errors.As(err, &e) {
		return e.Params
	}
	return nil
}

func (e *Error) Error() string { return e.Msg }
func (e *Error) Unwrap() error { return e.Err }

// KindOf returns the kind of err, or Internal if it is not an *Error.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return Internal
}

func newError(kind Kind, err error) *Error {
	return &Error{Kind: kind, Msg: err.Error(), Err: err}
}

func errorf(kind Kind, format string, args ...any) *Error {
	return &Error{Kind: kind, Msg: fmt.Sprintf(format, args...)}
}

// coded is an error with a code: text is its English message with values
// as {name}, params the names and values (name, value, …). The web words
// each code in the person's language; the test TestServerTexts writes the
// texts to the web's list (web/src/shared/servertexts/api.json).
func coded(kind Kind, code, text string, params ...string) *Error {
	msg, m := textcode.Fill(text, params...)
	return &Error{Kind: kind, Msg: msg, Code: code, Params: m}
}

// wrap sets the underlying cause of e.
func (e *Error) wrap(err error) *Error {
	e.Err = err
	return e
}

// storeError classifies errors of the store.
func storeError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return newError(NotFound, err)
	case errors.Is(err, store.ErrInvalid):
		return newError(Invalid, err)
	case errors.Is(err, store.ErrConflict):
		return newError(Conflict, err)
	}
	return newError(Internal, err)
}
