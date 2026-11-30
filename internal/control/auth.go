package control

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/mail"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/danielgtmn/ownmail/internal/store"
)

// Admins sign in with their e-mail address and password (argon2id, see
// internal/passwd) and get a session cookie. The very first admin is
// created in the first-run setup, which needs the one-time setup code
// printed to the log at start, so an exposed fresh instance cannot be
// taken over by whoever finds it first.

// A session ends after SessionIdleTimeout without use, and in any case
// SessionLifetime after it started.
const (
	SessionIdleTimeout = 3 * 24 * time.Hour
	SessionLifetime    = 30 * 24 * time.Hour
	// sessionTouchEvery: a session's last use is written at most this often.
	sessionTouchEvery = time.Minute
	// sessionCleanupEvery is how often ended sessions are removed.
	sessionCleanupEvery = time.Hour
)

// Sign-in throttling, counted in failed attempts within loginWindow:
//
//   - per address and client (loginMaxPerName): the client that guesses
//     an admin's password is stopped, also for the right password, without
//     locking that admin out everywhere else;
//   - per address over all clients (loginMaxPerAddress): bounds guessing
//     spread over many clients. It is what can still lock an admin out, and
//     only after that many failures within the window;
//   - per client over all addresses (loginMaxPerClient): once exceeded,
//     every wrong attempt from the client is answered "too many attempts",
//     but a correct password still signs in (as long as the two limits
//     above allow it). Many people may share one client address (an office,
//     a reverse proxy without -trusted-proxies), so this limit alone must
//     never shut out someone who knows their password; guessing is bounded
//     by the per-address limits anyway.
//
// The setup code counts per client. ChangePassword counts per admin.
const (
	loginWindow        = 15 * time.Minute
	loginMaxPerName    = 5
	loginMaxPerAddress = 50
	loginMaxPerClient  = 20
	// maxPasswordChecks bounds the sign-ins and password changes in flight;
	// beyond it requests are turned away instead of queueing for the
	// memory-hungry password hashing.
	maxPasswordChecks = 8
	// maxLimiterKeys bounds the memory of the attempt counters.
	maxLimiterKeys = 10_000
)

// signin is the state of signing in that lives in memory only.
type signin struct {
	mu sync.Mutex
	// setupCode is the one-time code of the first-run setup; "" once an
	// admin exists.
	setupCode string
	attempts  map[string][]time.Time
	checks    chan struct{}
	// dummyHash is verified against when the address is unknown, so a
	// wrong address takes as long as a wrong password.
	dummyHash string
}

// Admin is what callers see of an admin; never the password hash.
type Admin struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

func adminView(a store.Admin) Admin { return Admin{ID: a.ID, Email: a.Email, CreatedAt: a.CreatedAt} }

// Credentials are a sign-in attempt. ClientIP keys the attempt limit.
type Credentials struct {
	Email    string
	Password string
	ClientIP string
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	// crypto/rand.Read never fails on supported platforms.
	rand.Read(b)
	return b
}

func randomString(n int) string { return base64.RawURLEncoding.EncodeToString(randomBytes(n)) }

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// setupAlphabet leaves out letters and digits that are easily confused.
const setupAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func newSetupCode() string {
	var b strings.Builder
	// 32 symbols: each random byte maps without bias via its low 5 bits.
	for i, r := range randomBytes(24) {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		b.WriteByte(setupAlphabet[r&31])
	}
	return b.String()
}

// clientKey is the unit attempts are counted in per client: the address
// for IPv4, the /48 for IPv6 (one customer often gets a whole /48).
func clientKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	a = a.Unmap()
	if !a.Is6() {
		return a.String()
	}
	p, err := a.WithZone("").Prefix(48)
	if err != nil {
		return ip
	}
	return p.String()
}

func (s *Service) initSignIn(ctx context.Context) error {
	s.signin.attempts = map[string][]time.Time{}
	s.signin.checks = make(chan struct{}, maxPasswordChecks)
	h, err := mailboxHashSlots.Hash(randomString(24))
	if err != nil {
		return err
	}
	s.signin.dummyHash = h
	n, err := s.store.CountAdmins(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		s.signin.setupCode = newSetupCode()
	}
	return nil
}

// SetupCode returns the one-time code of the first-run setup, "" when the
// server is set up. cmd/ownmail prints it to the log at start.
func (s *Service) SetupCode() string {
	s.signin.mu.Lock()
	defer s.signin.mu.Unlock()
	return s.signin.setupCode
}

// SetupRequired reports whether there is no admin yet.
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	n, err := s.store.CountAdmins(ctx)
	if err != nil {
		return false, storeError(err)
	}
	return n == 0, nil
}

// limited tells whether key had max failed attempts within the window.
func (s *Service) limited(key string, max int) bool {
	s.signin.mu.Lock()
	defer s.signin.mu.Unlock()
	now := s.now()
	list := s.signin.attempts[key]
	kept := list[:0]
	for _, t := range list {
		if now.Sub(t) < loginWindow && !now.Before(t) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(s.signin.attempts, key)
		return false
	}
	s.signin.attempts[key] = kept
	return len(kept) >= max
}

// failed counts a failed attempt for each key.
func (s *Service) failed(keys ...string) {
	s.signin.mu.Lock()
	defer s.signin.mu.Unlock()
	if len(s.signin.attempts) >= maxLimiterKeys {
		// Drop everything older than the window first; when still full,
		// start over rather than grow without bound.
		now := s.now()
		for k, list := range s.signin.attempts {
			if len(list) == 0 || now.Sub(list[len(list)-1]) >= loginWindow {
				delete(s.signin.attempts, k)
			}
		}
		if len(s.signin.attempts) >= maxLimiterKeys {
			s.signin.attempts = map[string][]time.Time{}
		}
	}
	for _, k := range keys {
		s.signin.attempts[k] = append(s.signin.attempts[k], s.now())
	}
}

func (s *Service) forget(keys ...string) {
	s.signin.mu.Lock()
	defer s.signin.mu.Unlock()
	for _, k := range keys {
		delete(s.signin.attempts, k)
	}
}

var errThrottled = errorf(Throttled, "too many failed attempts; wait a few minutes and try again")

// passwordCheck takes a slot for hashing; false means too many are running.
func (s *Service) passwordCheck() (release func(), ok bool) {
	select {
	case s.signin.checks <- struct{}{}:
		return func() { <-s.signin.checks }, true
	default:
		return nil, false
	}
}

func validAdminEmail(v string) (string, error) {
	e := store.NormalizeEmail(v)
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || a.Name != "" || len(e) > 254 || !strings.Contains(e[strings.LastIndex(e, "@")+1:], ".") {
		return "", errorf(Invalid, "%q is not a valid e-mail address", strings.TrimSpace(v))
	}
	return e, nil
}

// newSession starts a session for an admin and returns the cookie value.
func (s *Service) newSession(ctx context.Context, adminID string) (string, error) {
	secret := randomString(32)
	now := s.now()
	err := s.store.CreateSession(ctx, store.Session{ID: sha256Hex(secret), AdminID: adminID, CreatedAt: now, LastSeenAt: now,
		ExpiresAt: now.Add(SessionLifetime)})
	if err != nil {
		return "", storeError(err)
	}
	return secret, nil
}

// Setup creates the first admin with the one-time setup code and signs
// them in. Once an admin exists it always answers Conflict.
func (s *Service) Setup(ctx context.Context, code string, c Credentials) (Admin, string, error) {
	alreadySetUp := errorf(Conflict, "the server is set up already; sign in instead")
	if needed, err := s.SetupRequired(ctx); err != nil {
		return Admin{}, "", err
	} else if !needed {
		return Admin{}, "", alreadySetUp
	}
	key := "setup:" + clientKey(c.ClientIP)
	if s.limited(key, loginMaxPerName) {
		return Admin{}, "", errThrottled
	}
	want := s.SetupCode()
	got := strings.ToUpper(strings.TrimSpace(code))
	if want == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		s.failed(key)
		return Admin{}, "", errorf(Invalid, "the setup code is wrong; it is in the server's log")
	}
	email, err := validAdminEmail(c.Email)
	if err != nil {
		return Admin{}, "", err
	}
	if err := validatePassword(c.Password); err != nil {
		return Admin{}, "", err
	}
	release, ok := s.passwordCheck()
	if !ok {
		return Admin{}, "", errThrottled
	}
	hash, err := mailboxHashSlots.Hash(c.Password)
	release()
	if err != nil {
		return Admin{}, "", newError(Internal, err)
	}
	a, err := s.store.CreateAdmin(ctx, email, hash, true)
	if errors.Is(err, store.ErrConflict) {
		return Admin{}, "", alreadySetUp
	}
	if err != nil {
		return Admin{}, "", storeError(err)
	}
	s.forget(key)
	s.signin.mu.Lock()
	s.signin.setupCode = ""
	s.signin.mu.Unlock()
	secret, err := s.newSession(ctx, a.ID)
	if err != nil {
		return Admin{}, "", err
	}
	s.record(ctx, Actor{Name: a.Email}, "setup", a.Email, "first admin created")
	return adminView(a), secret, nil
}

// SignIn checks an admin's address and password and starts a session.
func (s *Service) SignIn(ctx context.Context, c Credentials) (Admin, string, error) {
	email := store.NormalizeEmail(c.Email)
	client := clientKey(c.ClientIP)
	pairKey, nameKey, ck := "pair:"+email+"|"+client, "name:"+email, "client:"+client
	if s.limited(pairKey, loginMaxPerName) || s.limited(nameKey, loginMaxPerAddress) {
		return Admin{}, "", errThrottled
	}
	clientLimited := s.limited(ck, loginMaxPerClient)
	wrong := func() error {
		s.failed(pairKey, nameKey, ck)
		if clientLimited {
			return errThrottled
		}
		return errorf(Unauthenticated, "the e-mail address or the password is wrong")
	}
	if c.Password == "" || len(c.Password) > maxPasswordLen*4 {
		return Admin{}, "", wrong()
	}
	a, err := s.store.AdminByEmail(ctx, email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return Admin{}, "", storeError(err)
	}
	hash := a.PasswordHash
	if err != nil {
		hash = s.signin.dummyHash
	}
	release, ok := s.passwordCheck()
	if !ok {
		return Admin{}, "", errThrottled
	}
	good := mailboxHashSlots.Verify(hash, c.Password)
	release()
	if err != nil || !good {
		return Admin{}, "", wrong()
	}
	// Only this client's count for the address starts over: failures of
	// others keep counting against the address.
	s.forget(pairKey)
	secret, err := s.newSession(ctx, a.ID)
	if err != nil {
		return Admin{}, "", err
	}
	s.record(ctx, Actor{Name: a.Email}, "session.create", a.Email, "")
	return adminView(a), secret, nil
}

// SessionActor returns the actor of a session cookie value. Using a session
// keeps it alive, up to its full lifetime.
func (s *Service) SessionActor(ctx context.Context, secret string) (Actor, error) {
	ended := errorf(Unauthenticated, "your session has ended; please sign in again")
	if secret == "" || len(secret) > 128 {
		return Actor{}, ended
	}
	id := sha256Hex(secret)
	sess, err := s.store.Session(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return Actor{}, ended
	}
	if err != nil {
		return Actor{}, storeError(err)
	}
	now := s.now()
	if !now.Before(sess.ExpiresAt) || now.Sub(sess.LastSeenAt) >= SessionIdleTimeout {
		_ = s.store.DeleteSession(ctx, id)
		return Actor{}, ended
	}
	a, err := s.store.Admin(ctx, sess.AdminID)
	if errors.Is(err, store.ErrNotFound) {
		return Actor{}, ended
	}
	if err != nil {
		return Actor{}, storeError(err)
	}
	if now.Sub(sess.LastSeenAt) >= sessionTouchEvery {
		if err := s.store.TouchSession(ctx, id, now); err != nil && !errors.Is(err, store.ErrNotFound) {
			slog.Warn("could not record the use of a session", "err", err)
		}
	}
	return Actor{UserID: a.ID, Name: a.Email, Admin: true, Via: ViaSession, sessionID: id}, nil
}

// Me returns the signed-in admin.
func (s *Service) Me(ctx context.Context, a Actor) (Admin, error) {
	if err := needAuth(a); err != nil {
		return Admin{}, err
	}
	ad, err := s.store.Admin(ctx, a.UserID)
	if err != nil {
		return Admin{}, storeError(err)
	}
	return adminView(ad), nil
}

// SignOut ends the session with the cookie value secret.
func (s *Service) SignOut(ctx context.Context, secret string) error {
	if secret == "" {
		return nil
	}
	if err := s.store.DeleteSession(ctx, sha256Hex(secret)); err != nil {
		return storeError(err)
	}
	return nil
}

// ChangePassword replaces the signed-in admin's password; their other
// sessions end.
func (s *Service) ChangePassword(ctx context.Context, a Actor, current, next string) error {
	if err := needSession(a, "changing the password"); err != nil {
		return err
	}
	key := "change:" + a.UserID
	if s.limited(key, loginMaxPerName) {
		return errThrottled
	}
	ad, err := s.store.Admin(ctx, a.UserID)
	if err != nil {
		return storeError(err)
	}
	release, ok := s.passwordCheck()
	if !ok {
		return errThrottled
	}
	good := mailboxHashSlots.Verify(ad.PasswordHash, current)
	release()
	if !good {
		s.failed(key)
		return errorf(Invalid, "the current password is wrong")
	}
	if err := validatePassword(next); err != nil {
		return err
	}
	hash, err := hashPassword(next)
	if err != nil {
		return newError(Internal, err)
	}
	if err := s.store.SetAdminPassword(ctx, ad.ID, hash, a.sessionID); err != nil {
		return storeError(err)
	}
	s.record(ctx, a, "admin.password", ad.Email, "")
	return nil
}

// Admins lists the admins.
func (s *Service) Admins(ctx context.Context, a Actor) ([]Admin, error) {
	if err := needAdminRead(a); err != nil {
		return nil, err
	}
	list, err := s.store.Admins(ctx)
	if err != nil {
		return nil, storeError(err)
	}
	out := make([]Admin, len(list))
	for i, ad := range list {
		out[i] = adminView(ad)
	}
	return out, nil
}

// CreateAdmin adds an admin with a password the creating admin passes on.
func (s *Service) CreateAdmin(ctx context.Context, a Actor, email, password string) (Admin, error) {
	if err := needSession(a, "adding admins"); err != nil {
		return Admin{}, err
	}
	e, err := validAdminEmail(email)
	if err != nil {
		return Admin{}, err
	}
	if err := validatePassword(password); err != nil {
		return Admin{}, err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return Admin{}, newError(Internal, err)
	}
	ad, err := s.store.CreateAdmin(ctx, e, hash, false)
	if err != nil {
		return Admin{}, storeError(err)
	}
	s.record(ctx, a, "admin.create", ad.Email, "")
	return adminView(ad), nil
}

// DeleteAdmin removes an admin; the last one stays.
func (s *Service) DeleteAdmin(ctx context.Context, a Actor, id string) error {
	if err := needSession(a, "removing admins"); err != nil {
		return err
	}
	ad, err := s.store.Admin(ctx, id)
	if err != nil {
		return storeError(err)
	}
	if err := s.store.DeleteAdmin(ctx, ad.ID); err != nil {
		return storeError(err)
	}
	s.record(ctx, a, "admin.delete", ad.Email, "")
	return nil
}

// ResetAdminPassword sets a new password for the admin with the address
// and ends all their sessions: local recovery on the server's command line
// (ownmail admin reset-password), never reachable over the network.
func (s *Service) ResetAdminPassword(ctx context.Context, email, password string) error {
	ad, err := s.store.AdminByEmail(ctx, email)
	if err != nil {
		return storeError(err)
	}
	if err := validatePassword(password); err != nil {
		return err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return newError(Internal, err)
	}
	if err := s.store.SetAdminPassword(ctx, ad.ID, hash, ""); err != nil {
		return storeError(err)
	}
	s.record(ctx, System, "admin.password-reset", ad.Email, "on the command line")
	return nil
}

// NewPassword makes a random password that meets the rules, for the
// command line reset.
func NewPassword() string { return randomString(18) }

// runSessionCleanup removes ended sessions now and then.
func (s *Service) runSessionCleanup(ctx context.Context) {
	for {
		now := s.now()
		if err := s.store.DeleteExpiredSessions(ctx, now, now.Add(-SessionIdleTimeout)); err != nil && ctx.Err() == nil {
			slog.Warn("could not remove ended sessions", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(sessionCleanupEvery):
		}
	}
}
