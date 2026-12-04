package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// Access tokens let AI programs and scripts use the administration: as
// "Authorization: Bearer oma_..." on the administration API (/api/...) and
// its MCP endpoint (/api/mcp). A token acts with the rights of the admin
// who made it, narrowed to reading with access "read". Only the SHA-256 of
// a token is stored; the token itself is shown once, when it is made.
// Tokens are managed only by an admin signed in with a password, never
// with a token, so a leaked token cannot make itself new ones.

// TokenPrefix starts every admin access token, so it is told apart from
// the app passwords of mailboxes ("op_...") at a glance and by programs
// that look for leaked secrets.
const TokenPrefix = "oma_"

// MaxTokenDays is the longest expiry that can be chosen for a token, short
// of never.
const MaxTokenDays = 3650

// tokenTouchEvery: a token's last use is written at most this often.
const tokenTouchEvery = time.Minute

// Token is what callers see of an access token; the secret is only shown
// once, in NewToken.
type Token struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Access     string     `json:"access"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	// ExpiresAt is when the token stops working; null means never.
	ExpiresAt *time.Time `json:"expires_at"`
	Expired   bool       `json:"expired"`
	// MayForwardOutside: a token with write access may point forwarding
	// and aliases at addresses outside this server's domains.
	MayForwardOutside bool `json:"may_forward_outside"`
}

// TokenOptions are the choices for a new token besides name, access and
// expiry. MayForwardOutside lets a token with write access point
// forwarding and aliases at addresses outside this server's domains; new
// tokens may not unless it is set.
type TokenOptions struct {
	MayForwardOutside bool
}

// NewToken is a freshly made token with its secret.
type NewToken struct {
	Token
	Secret string `json:"token"`
}

func (s *Service) tokenView(t store.AdminToken) Token {
	return Token{ID: t.ID, Name: t.Name, Access: t.Access, CreatedAt: t.CreatedAt, LastUsedAt: t.LastUsedAt,
		ExpiresAt: t.ExpiresAt, Expired: tokenExpired(t, s.now()), MayForwardOutside: t.Access == "write" && !t.NoOutsideForwarding}
}

func tokenExpired(t store.AdminToken, now time.Time) bool {
	return t.ExpiresAt != nil && !now.Before(*t.ExpiresAt)
}

// Tokens lists the actor's own access tokens.
func (s *Service) Tokens(ctx context.Context, a Actor) ([]Token, error) {
	if err := needSession(a, "managing access tokens"); err != nil {
		return nil, err
	}
	list, err := s.store.AdminTokens(ctx, a.UserID)
	if err != nil {
		return nil, storeError(err)
	}
	out := make([]Token, len(list))
	for i, t := range list {
		out[i] = s.tokenView(t)
	}
	return out, nil
}

// CreateToken makes an access token for the actor. access is "read" or
// "write"; expiresInDays 0 means the token never expires; opts (at most
// one) has the other choices.
func (s *Service) CreateToken(ctx context.Context, a Actor, name, access string, expiresInDays int, opts ...TokenOptions) (NewToken, error) {
	if err := needSession(a, "managing access tokens"); err != nil {
		return NewToken{}, err
	}
	name, err := shortName(name, "access token (the program that uses it)")
	if err != nil {
		return NewToken{}, err
	}
	if access == "" {
		access = "write"
	}
	if access != "read" && access != "write" {
		return NewToken{}, errorf(Invalid, "access must be \"read\" or \"write\"")
	}
	if expiresInDays < 0 || expiresInDays > MaxTokenDays {
		return NewToken{}, coded(Invalid, "token_expiry_range", "a token can expire after 1 to {max} days; leave the expiry out for one that never expires", "max", strconv.Itoa(MaxTokenDays))
	}
	var expires *time.Time
	if expiresInDays > 0 {
		at := s.now().Add(time.Duration(expiresInDays) * 24 * time.Hour)
		expires = &at
	}
	var o TokenOptions
	if len(opts) > 0 {
		o = opts[0]
	}
	if o.MayForwardOutside && access != "write" {
		return NewToken{}, coded(Invalid, "token_forward_needs_write", "only a token with write access can be allowed to forward mail to outside addresses")
	}
	secret := TokenPrefix + randomString(32)
	t, err := s.store.CreateAdminToken(ctx, store.AdminToken{AdminID: a.UserID, Name: name, Hash: sha256Hex(secret), Access: access,
		ExpiresAt: expires, NoOutsideForwarding: !o.MayForwardOutside})
	if err != nil {
		return NewToken{}, storeError(err)
	}
	lifetime := "never expires"
	if expiresInDays > 0 {
		lifetime = fmt.Sprintf("expires after %d days", expiresInDays)
	}
	detail := fmt.Sprintf("%s access, %s", access, lifetime)
	if o.MayForwardOutside {
		detail += ", may forward mail to outside addresses"
	}
	s.record(ctx, a, "token.create", name, detail)
	return NewToken{Token: s.tokenView(t), Secret: secret}, nil
}

// DeleteToken revokes one of the actor's own tokens; it stops working at
// once.
func (s *Service) DeleteToken(ctx context.Context, a Actor, id string) error {
	if err := needSession(a, "managing access tokens"); err != nil {
		return err
	}
	list, err := s.store.AdminTokens(ctx, a.UserID)
	if err != nil {
		return storeError(err)
	}
	for _, t := range list {
		if t.ID != id {
			continue
		}
		if err := s.store.DeleteAdminToken(ctx, a.UserID, t.ID); err != nil {
			return storeError(err)
		}
		s.record(ctx, a, "token.delete", t.Name, "")
		return nil
	}
	return coded(NotFound, "token_not_found", "access token not found")
}

// TokenActor returns the actor of an access token: the admin who made it,
// read-only for a token with access "read". A revoked or expired token,
// or one of a removed admin, is Unauthenticated.
func (s *Service) TokenActor(ctx context.Context, token string) (Actor, error) {
	invalid := coded(Unauthenticated, "token_invalid", "the access token is not valid")
	if !strings.HasPrefix(token, TokenPrefix) || len(token) > 128 {
		return Actor{}, invalid
	}
	t, err := s.store.AdminTokenByHash(ctx, sha256Hex(token))
	if errors.Is(err, store.ErrNotFound) {
		return Actor{}, invalid
	}
	if err != nil {
		return Actor{}, storeError(err)
	}
	now := s.now()
	if tokenExpired(t, now) {
		return Actor{}, invalid
	}
	ad, err := s.store.Admin(ctx, t.AdminID)
	if errors.Is(err, store.ErrNotFound) {
		return Actor{}, invalid
	}
	if err != nil {
		return Actor{}, storeError(err)
	}
	if t.LastUsedAt == nil || now.Sub(*t.LastUsedAt) >= tokenTouchEvery || now.Before(*t.LastUsedAt) {
		if err := s.store.TouchAdminToken(ctx, t.ID, now); err != nil && !errors.Is(err, store.ErrNotFound) {
			slog.Warn("could not record the use of an access token", "err", err)
		}
	}
	// The token acts as its admin: one limited to some domains reaches only
	// those, as they are now.
	a, err := s.adminActor(ctx, ad, ViaToken)
	if err != nil {
		return Actor{}, err
	}
	a.ReadOnly, a.tokenName, a.noOutsideForwarding = t.Access != "write", t.Name, t.NoOutsideForwarding
	return a, nil
}

// needInside refuses, for a token that may not forward outside, targets
// outside this server's mail domains that were not there before (before:
// the targets already set, which may stay).
func (s *Service) needInside(ctx context.Context, a Actor, targets, before []string) error {
	if !a.noOutsideForwarding {
		return nil
	}
	var outside []string
	for _, t := range targets {
		if slices.Contains(before, t) {
			continue
		}
		_, domain, ok := config.SplitAddress(t)
		if !ok {
			continue
		}
		if _, err := s.store.MailDomain(ctx, domain); errors.Is(err, store.ErrNotFound) {
			outside = append(outside, t)
		} else if err != nil {
			return storeError(err)
		}
	}
	if len(outside) == 0 {
		return nil
	}
	return errorf(Forbidden, "this access token may not send mail on to addresses outside this server's domains (%s); "+
		"an administrator signed in with a password can, or a token made with that allowed", strings.Join(outside, ", "))
}
