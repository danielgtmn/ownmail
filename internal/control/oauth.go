package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/ownlabs-dev/sesam/v2"
	"github.com/ownlabs-dev/sesam/v2/plugins/oauthserver"

	"github.com/ownlabs-dev/ownmail/internal/store"
)

// Programs that cannot send an access token header (claude.ai, ChatGPT)
// connect to the administration for AI programs (/api/mcp) with OAuth
// (#25): the program sends the admin to OwnMail, the admin signs in and
// agrees on a consent page, choosing what the program may do like for an
// access token, and the program gets tokens for /api/mcp.
//
// The authorization server is sesam's oauthserver plugin on a sesam
// instance of its own (the sign-in's instance has no public address):
// its endpoints are below OAuthBasePath, its issuer is
// https://<mail host>/api/oauth and the resource https://<mail host>/api/mcp.
// The well-known documents carry those paths, so they do not collide with
// the authorization server of the mailboxes' /mcp, which uses the root
// ones. The instance is made again when the mail host changes.
//
// What a program may do is not its scopes (there is one, "admin") but the
// grant chosen on the consent page (store.OAuthGrant): read or write, and
// whether it may forward outside. An actor of such a program has
// Via ViaOAuth and is treated like an access token: never what needs a
// person or a password session.

const (
	// OAuthBasePath is where the authorization server's endpoints are.
	OAuthBasePath = "/api/oauth"
	// oauthScope is the one scope offered.
	oauthScope = "admin"
	// oauthLoginPath and oauthConsentPath are the administration's pages:
	// /admin/?return_to=… signs in and goes back, /admin/?request=… asks.
	oauthLoginPath   = "/admin/"
	oauthConsentPath = "/admin/"
	// oauthClientUnused: programs that registered themselves and were
	// never agreed to are removed after this.
	oauthClientUnused = 24 * time.Hour
	// oauthRegisterPerHour bounds registrations per client address.
	oauthRegisterPerHour = 20
)

// OAuthWellKnown are the paths of the metadata documents.
const (
	OAuthServerMetadataPath   = "/.well-known/oauth-authorization-server" + OAuthBasePath
	OAuthResourceMetadataPath = "/.well-known/oauth-protected-resource/api/mcp"
)

// oauthEndpoints are the plugin's endpoints OwnMail serves; the consent
// endpoints are OwnMail's own API (internal/api), the rest of sesam's
// handler is not served.
var oauthEndpoints = []string{"/oauth2/authorize", "/oauth2/token", "/oauth2/revoke", "/oauth2/register"}

// oauthServer is the authorization server for one mail host.
type oauthServer struct {
	host     string
	auth     *sesam.Auth
	plugin   *oauthserver.Plugin
	resource string
}

type oauthState struct {
	mu  sync.Mutex
	cur *oauthServer
}

// oauth returns the authorization server for the current mail host.
func (s *Service) oauth(ctx context.Context) (*oauthServer, error) {
	host := s.MailHost()
	if host == "" {
		return nil, coded(Conflict, "server_name_unset", "the mail server's name is not set yet")
	}
	s.oauthSt.mu.Lock()
	defer s.oauthSt.mu.Unlock()
	if c := s.oauthSt.cur; c != nil && c.host == host {
		return c, nil
	}
	base := "https://" + host
	p := oauthserver.New(oauthserver.Options{
		LoginURL:          oauthLoginPath,
		ConsentURL:        oauthConsentPath,
		Scopes:            map[string]string{oauthScope: "Manage this mail server"},
		DefaultScopes:     []string{oauthScope},
		Resources:         []string{base + "/api/mcp"},
		Issuer:            base + OAuthBasePath,
		AllowRegistration: true,
	})
	a, err := sesam.New(sesam.Config{
		Store:    s.store.Ablage(),
		BaseURL:  base,
		BasePath: OAuthBasePath,
		Session:  sesam.SessionConfig{IdleTimeout: SessionIdleTimeout, MaxLifetime: SessionLifetime},
		Now:      func() time.Time { return s.now() },
		Plugins:  []sesam.Plugin{p},
	})
	if err != nil {
		return nil, newError(Internal, err)
	}
	if err := a.Migrate(ctx); err != nil {
		return nil, newError(Internal, fmt.Errorf("oauth tables: %w", err))
	}
	s.oauthSt.cur = &oauthServer{host: host, auth: a, plugin: p, resource: base + "/api/mcp"}
	return s.oauthSt.cur, nil
}

// OAuthResourceMetadata is the address of /api/mcp's metadata document,
// for the WWW-Authenticate answer of /api/mcp; "" without a mail host.
func (s *Service) OAuthResourceMetadata() string {
	host := s.MailHost()
	if host == "" {
		return ""
	}
	return "https://" + host + OAuthResourceMetadataPath
}

// OAuthHandler serves the authorization server: the two metadata
// documents and the endpoints below OAuthBasePath. session returns the
// session secret of the request (the administration's cookie), so the
// authorize endpoint knows who is signed in; clientIP the client's
// address, to limit registrations.
func (s *Service) OAuthHandler(session func(*http.Request) string, clientIP func(*http.Request) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o, err := s.oauth(r.Context())
		if err != nil {
			http.Error(w, "connecting programs needs the mail server's name; set it in the settings", http.StatusNotFound)
			return
		}
		switch r.URL.Path {
		case OAuthServerMetadataPath:
			o.plugin.Metadata().ServeHTTP(w, r)
			return
		case OAuthResourceMetadataPath:
			o.plugin.ResourceMetadata(oauthserver.ProtectOptions{Resource: o.resource, Scopes: []string{oauthScope},
				Name: "OwnMail administration"}).ServeHTTP(w, r)
			return
		}
		sub, ok := strings.CutPrefix(r.URL.Path, OAuthBasePath)
		if !ok || !slices.Contains(oauthEndpoints, sub) {
			http.NotFound(w, r)
			return
		}
		switch sub {
		case "/oauth2/authorize":
			if secret := session(r); secret != "" {
				if sess, u, err := s.auth.Session(r.Context(), secret); err == nil {
					r = r.WithContext(sesam.WithCurrent(r.Context(), sesam.Current{Session: sess, User: u}))
				}
			}
		case "/oauth2/register":
			if r.Method == http.MethodPost {
				err := s.auth.Limit(r.Context(), "ownmail:oauth-register:"+clientKey(clientIP(r)), oauthRegisterPerHour, time.Hour)
				if errors.Is(err, sesam.ErrRateLimited) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusTooManyRequests)
					_, _ = w.Write([]byte(`{"error":"invalid_request","error_description":"Too many programs registered from this address; try again later."}`))
					return
				} else if err != nil {
					http.Error(w, "something went wrong on the server", http.StatusInternalServerError)
					return
				}
			}
		}
		o.auth.Handler().ServeHTTP(w, r)
	})
}

// OAuthActor returns the actor of an OAuth access token for /api/mcp: the
// admin who agreed, with what they allowed the program. Unauthenticated
// when the token is unknown, expired or for another server name, or the
// grant is gone.
func (s *Service) OAuthActor(ctx context.Context, token string) (Actor, error) {
	invalid := coded(Unauthenticated, "token_invalid", "the access token is not valid")
	o, err := s.oauth(ctx)
	if err != nil {
		return Actor{}, invalid
	}
	acc, err := o.plugin.Verify(ctx, token, o.resource)
	if errors.Is(err, oauthserver.ErrInvalidToken) {
		return Actor{}, invalid
	}
	if err != nil {
		return Actor{}, newError(Internal, err)
	}
	ad, err := s.store.AdminByAuthUserID(ctx, acc.User.ID)
	if errors.Is(err, store.ErrNotFound) {
		return Actor{}, invalid
	}
	if err != nil {
		return Actor{}, storeError(err)
	}
	g, err := s.store.OAuthGrant(ctx, ad.ID, acc.ClientID)
	if errors.Is(err, store.ErrNotFound) {
		return Actor{}, invalid
	}
	if err != nil {
		return Actor{}, storeError(err)
	}
	a, err := s.adminActor(ctx, ad, ViaOAuth)
	if err != nil {
		return Actor{}, err
	}
	name := acc.ClientID
	if c, err := o.plugin.Client(ctx, acc.ClientID); err == nil && c.Name != "" {
		name = programName(c.Name)
	}
	a.ReadOnly, a.tokenName, a.noOutsideForwarding = g.Access != "write", name, !g.MayForwardOutside
	return a, nil
}

// programName cleans a name a program gives itself: no control or format
// characters, at most 64 characters.
func programName(n string) string {
	n = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, n)
	n = strings.Join(strings.Fields(n), " ")
	if r := []rune(n); len(r) > 64 {
		n = string(r[:64]) + "…"
	}
	return n
}

// OAuthProgram is a program, as the consent page and the list of
// connected programs show it. Name is what the program says about itself.
type OAuthProgram struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Site is the program's own address, if it gave one; Host where it
	// sends the admin back to.
	Site string `json:"site,omitempty"`
	// SelfRegistered: the program registered itself, so nothing about it
	// is checked; false for one identified by the address of its
	// description (the program's site vouches for it).
	SelfRegistered bool `json:"self_registered"`
}

// OAuthRequest is an authorization request waiting on the consent page.
type OAuthRequest struct {
	Program OAuthProgram `json:"program"`
	// ReturnTo is the host the admin is sent back to.
	ReturnTo string `json:"return_to"`
	// Access and MayForwardOutside are what the admin allowed the program
	// last time, to start from; Access "" when it is new.
	Access            string `json:"access"`
	MayForwardOutside bool   `json:"may_forward_outside"`
}

func programOf(c oauthserver.Client) OAuthProgram {
	p := OAuthProgram{ID: c.ID, Name: programName(c.Name), Site: c.URI, SelfRegistered: c.Kind == oauthserver.KindDynamic}
	if p.Name == "" {
		p.Name = c.ID
	}
	return p
}

func hostOf(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return ""
	}
	return p.Host
}

// oauthUser is the sesam user of the signed-in admin.
func (s *Service) oauthUser(ctx context.Context, a Actor) (string, error) {
	if err := needSession(a, "connecting a program"); err != nil {
		return "", err
	}
	ad, err := s.store.Admin(ctx, a.UserID)
	if err != nil {
		return "", storeError(err)
	}
	if ad.AuthUserID == "" {
		return "", coded(Conflict, "sign_in_again", "sign in again first")
	}
	return ad.AuthUserID, nil
}

var errRequestEnded = coded(NotFound, "oauth_request_ended", "this request has ended; start again from the program")

// PendingOAuthRequest returns the request the consent page asks about.
// Only with a password session.
func (s *Service) PendingOAuthRequest(ctx context.Context, a Actor, id string) (OAuthRequest, error) {
	uid, err := s.oauthUser(ctx, a)
	if err != nil {
		return OAuthRequest{}, err
	}
	o, err := s.oauth(ctx)
	if err != nil {
		return OAuthRequest{}, err
	}
	req, err := o.plugin.PendingRequest(ctx, uid, id)
	if err != nil {
		return OAuthRequest{}, oauthError(err)
	}
	out := OAuthRequest{Program: programOf(req.Client), ReturnTo: hostOf(req.RedirectURI)}
	if g, err := s.store.OAuthGrant(ctx, a.UserID, req.Client.ID); err == nil {
		out.Access, out.MayForwardOutside = g.Access, g.MayForwardOutside
	}
	return out, nil
}

// OAuthDecision is the admin's answer on the consent page.
type OAuthDecision struct {
	Accept bool `json:"accept"`
	// Access "read" or "write"; MayForwardOutside only with "write".
	Access            string `json:"access"`
	MayForwardOutside bool   `json:"may_forward_outside"`
}

// DecideOAuthRequest answers the request and returns where to send the
// admin: back to the program, with a code or with a refusal.
func (s *Service) DecideOAuthRequest(ctx context.Context, a Actor, id string, d OAuthDecision) (string, error) {
	uid, err := s.oauthUser(ctx, a)
	if err != nil {
		return "", err
	}
	o, err := s.oauth(ctx)
	if err != nil {
		return "", err
	}
	req, err := o.plugin.PendingRequest(ctx, uid, id)
	if err != nil {
		return "", oauthError(err)
	}
	prog := programOf(req.Client)
	if d.Accept {
		if d.Access != "read" && d.Access != "write" {
			return "", errorf(Invalid, `access must be "read" or "write"`)
		}
		if d.Access != "write" {
			d.MayForwardOutside = false
		}
		if err := s.store.PutOAuthGrant(ctx, store.OAuthGrant{AdminID: a.UserID, ClientID: req.Client.ID, Access: d.Access,
			MayForwardOutside: d.MayForwardOutside}); err != nil {
			return "", storeError(err)
		}
	}
	to, err := o.plugin.Decide(ctx, uid, id, d.Accept)
	if err != nil {
		return "", oauthError(err)
	}
	if d.Accept {
		detail := map[string]string{"read": "read only", "write": "read and change"}[d.Access]
		if d.MayForwardOutside {
			detail += ", may forward mail to outside addresses"
		}
		s.record(ctx, a, "oauth.connect", prog.Name, detail)
	}
	return to, nil
}

// ConnectedProgram is a program an admin connected.
type ConnectedProgram struct {
	Program           OAuthProgram `json:"program"`
	Access            string       `json:"access"`
	MayForwardOutside bool         `json:"may_forward_outside"`
	ConnectedAt       time.Time    `json:"connected_at"`
}

// ConnectedPrograms lists the programs the signed-in admin connected.
func (s *Service) ConnectedPrograms(ctx context.Context, a Actor) ([]ConnectedProgram, error) {
	uid, err := s.oauthUser(ctx, a)
	if err != nil {
		return nil, err
	}
	o, err := s.oauth(ctx)
	if err != nil {
		return []ConnectedProgram{}, nil
	}
	consents, err := o.plugin.Consents(ctx, uid)
	if err != nil {
		return nil, newError(Internal, err)
	}
	grants, err := s.store.OAuthGrants(ctx, a.UserID)
	if err != nil {
		return nil, storeError(err)
	}
	out := []ConnectedProgram{}
	for _, c := range consents {
		i := slices.IndexFunc(grants, func(g store.OAuthGrant) bool { return g.ClientID == c.Client.ID })
		if i < 0 {
			continue
		}
		out = append(out, ConnectedProgram{Program: programOf(c.Client), Access: grants[i].Access,
			MayForwardOutside: grants[i].MayForwardOutside, ConnectedAt: grants[i].UpdatedAt})
	}
	return out, nil
}

// DisconnectProgram takes back what the signed-in admin allowed a
// program: its tokens stop working at once.
func (s *Service) DisconnectProgram(ctx context.Context, a Actor, clientID string) error {
	uid, err := s.oauthUser(ctx, a)
	if err != nil {
		return err
	}
	o, err := s.oauth(ctx)
	if err != nil {
		return err
	}
	name := clientID
	if c, err := o.plugin.Client(ctx, clientID); err == nil {
		name = programOf(c).Name
	}
	err = o.plugin.RevokeConsent(ctx, uid, clientID)
	if errors.Is(err, sesam.ErrNotFound) {
		if _, gerr := s.store.OAuthGrant(ctx, a.UserID, clientID); gerr != nil {
			return coded(NotFound, "program_not_connected", "program not connected")
		}
	} else if err != nil {
		return newError(Internal, err)
	}
	if err := s.store.DeleteOAuthGrant(ctx, a.UserID, clientID); err != nil {
		return storeError(err)
	}
	s.record(ctx, a, "oauth.disconnect", name, "")
	return nil
}

// oauthError translates the plugin's errors of the consent endpoints.
func oauthError(err error) error {
	var se *sesam.Error
	switch {
	case errors.Is(err, oauthserver.ErrRequestExpired), errors.Is(err, sesam.ErrNotFound):
		return errRequestEnded
	case errors.As(err, &se) && se.Status == http.StatusNotFound:
		return errRequestEnded
	}
	return newError(Internal, err)
}

// pruneOAuthClients removes programs that registered themselves but were
// not agreed to by anyone for oauthClientUnused, and what has expired.
func (s *Service) pruneOAuthClients(ctx context.Context) error {
	s.oauthSt.mu.Lock()
	o := s.oauthSt.cur
	s.oauthSt.mu.Unlock()
	if o == nil {
		if s.MailHost() == "" {
			return nil
		}
		var err error
		if o, err = s.oauth(ctx); err != nil {
			return err
		}
	}
	if err := o.auth.DeleteExpired(ctx); err != nil {
		return err
	}
	clients, err := o.plugin.Clients(ctx)
	if err != nil {
		return err
	}
	admins, err := s.store.Admins(ctx)
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, ad := range admins {
		if ad.AuthUserID == "" {
			continue
		}
		consents, err := o.plugin.Consents(ctx, ad.AuthUserID)
		if err != nil {
			return err
		}
		for _, c := range consents {
			used[c.Client.ID] = true
		}
	}
	now := s.now()
	for _, c := range clients {
		if c.Kind != oauthserver.KindDynamic || used[c.ID] || now.Sub(c.CreatedAt) < oauthClientUnused {
			continue
		}
		if err := o.plugin.DeleteClient(ctx, c.ID); err != nil && !errors.Is(err, sesam.ErrNotFound) {
			return err
		}
	}
	return nil
}

// runOAuthCleanup prunes programs now and then.
func (s *Service) runOAuthCleanup(ctx context.Context) {
	for {
		if err := s.pruneOAuthClients(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("could not remove unused programs", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(sessionCleanupEvery):
		}
	}
}
