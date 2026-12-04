package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

const (
	testRedirect = "http://127.0.0.1:8976/callback"
	testResource = "https://mail.example.net/api/mcp"
)

// noRedirects is a client that shows redirects instead of following them.
var noRedirects = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func getJSON(t *testing.T, u string, into any) *http.Response {
	t.Helper()
	res, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if into != nil {
		if err := json.NewDecoder(res.Body).Decode(into); err != nil {
			t.Fatalf("%s: %v", u, err)
		}
	}
	return res
}

// register registers a program the way ChatGPT does (RFC 7591).
func (e *env) register(t *testing.T, name string) string {
	t.Helper()
	body := `{"client_name":"` + name + `","redirect_uris":["` + testRedirect + `"],"token_endpoint_auth_method":"none",` +
		`"grant_types":["authorization_code","refresh_token"],"response_types":["code"]}`
	res, err := http.Post(e.srv.URL+control.OAuthBasePath+"/oauth2/register", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out struct {
		ClientID string `json:"client_id"`
	}
	json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != http.StatusCreated || out.ClientID == "" {
		t.Fatalf("register: %d %+v", res.StatusCode, out)
	}
	return out.ClientID
}

// authorize starts the flow signed in (or not) and returns where the
// browser is sent: the sign-in page, the consent page or the program.
func (e *env) authorize(t *testing.T, clientID, challenge string, signedIn bool) *url.URL {
	t.Helper()
	q := url.Values{"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {testRedirect}, "state": {"st"},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"}, "resource": {testResource}}
	req, _ := http.NewRequest("GET", e.srv.URL+control.OAuthBasePath+"/oauth2/authorize?"+q.Encode(), nil)
	if signedIn {
		req.AddCookie(&http.Cookie{Name: "s", Value: e.session})
	}
	res, err := noRedirects.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("authorize: %d", res.StatusCode)
	}
	u, _ := url.Parse(res.Header.Get("Location"))
	return u
}

func (e *env) exchange(t *testing.T, clientID, code, verifier string) (string, string) {
	t.Helper()
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {testRedirect},
		"client_id": {clientID}, "code_verifier": {verifier}, "resource": {testResource}}
	res, err := http.PostForm(e.srv.URL+control.OAuthBasePath+"/oauth2/token", form)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	json.NewDecoder(res.Body).Decode(&tok)
	if res.StatusCode != http.StatusOK || tok.AccessToken == "" {
		t.Fatalf("token: %d", res.StatusCode)
	}
	return tok.AccessToken, tok.RefreshToken
}

// connectProgram runs the whole flow and returns an access token.
func (e *env) connectProgram(t *testing.T, name string, d control.OAuthDecision) (clientID, token string) {
	t.Helper()
	ctx := context.Background()
	clientID = e.register(t, name)
	verifier := strings.Repeat("v", 50)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	// Not signed in: to the sign-in page, which comes back here.
	if u := e.authorize(t, clientID, challenge, false); u.Path != "/admin/" || !strings.HasPrefix(u.Query().Get("return_to"), control.OAuthBasePath+"/oauth2/authorize?") {
		t.Fatalf("not signed in: %s", u)
	}
	u := e.authorize(t, clientID, challenge, true)
	id := u.Query().Get("request")
	if u.Path != "/admin/" || id == "" {
		t.Fatalf("consent page: %s", u)
	}
	req, err := e.svc.PendingOAuthRequest(ctx, e.admin, id)
	if err != nil || req.Program.Name != name || !req.Program.SelfRegistered || req.ReturnTo != "127.0.0.1:8976" {
		t.Fatalf("request: %+v %v", req, err)
	}
	to, err := e.svc.DecideOAuthRequest(ctx, e.admin, id, d)
	if err != nil {
		t.Fatal(err)
	}
	back, _ := url.Parse(to)
	code := back.Query().Get("code")
	if !strings.HasPrefix(to, testRedirect) || code == "" || back.Query().Get("state") != "st" {
		t.Fatalf("back to the program: %s", to)
	}
	token, _ = e.exchange(t, clientID, code, verifier)
	return clientID, token
}

func TestOAuthDiscovery(t *testing.T) {
	e := newEnv(t)
	// Without a token, /api/mcp names its metadata.
	res, err := http.Post(e.srv.URL+Path, "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if h := res.Header.Get("WWW-Authenticate"); res.StatusCode != 401 ||
		!strings.Contains(h, `resource_metadata="https://mail.example.net/.well-known/oauth-protected-resource/api/mcp"`) {
		t.Fatalf("challenge %d %q", res.StatusCode, h)
	}
	var rm struct {
		Resource string   `json:"resource"`
		Servers  []string `json:"authorization_servers"`
	}
	getJSON(t, e.srv.URL+control.OAuthResourceMetadataPath, &rm)
	if rm.Resource != testResource || len(rm.Servers) != 1 || rm.Servers[0] != "https://mail.example.net/api/oauth" {
		t.Fatalf("resource metadata %+v", rm)
	}
	var am map[string]any
	getJSON(t, e.srv.URL+control.OAuthServerMetadataPath, &am)
	if am["issuer"] != "https://mail.example.net/api/oauth" || am["token_endpoint"] != "https://mail.example.net/api/oauth/oauth2/token" ||
		am["registration_endpoint"] == nil {
		t.Fatalf("server metadata %+v", am)
	}
	// Only the endpoints programs need are served; sesam's consent and
	// sign-in endpoints are not (the consent page uses OwnMail's API).
	for _, p := range []string{"/oauth2/consents", "/oauth2/request?id=x", "/session", "/sign-in"} {
		if res := getJSON(t, e.srv.URL+control.OAuthBasePath+p, nil); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
}

func TestOAuthConnectedProgram(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	// Read and change, but not outside.
	clientID, token := e.connectProgram(t, "Claude", control.OAuthDecision{Accept: true, Access: "write"})
	cs := e.connect(t, token)
	run[mailDomainOutput](t, cs, "enable_mail_domain", map[string]any{"domain": "example.com"})
	if msg := failing(t, cs, "set_mail_alias", map[string]any{"domain": "example.com", "local_part": "out", "targets": []string{"someone@elsewhere.test"}}); !strings.Contains(msg, "outside") {
		t.Fatalf("outside forwarding: %s", msg)
	}
	acts, err := e.svc.Activities(ctx, e.admin, 10)
	if err != nil || !slices.ContainsFunc(acts, func(a control.Activity) bool {
		return a.Action == "mail.domain.enable" && a.Actor == "admin@example.org via program Claude"
	}) || !slices.ContainsFunc(acts, func(a control.Activity) bool {
		return a.Action == "oauth.connect" && a.Target == "Claude" && a.Detail == "read and change"
	}) {
		t.Fatalf("activity %+v %v", acts, err)
	}
	list, err := e.svc.ConnectedPrograms(ctx, e.admin)
	if err != nil || len(list) != 1 || list[0].Program.ID != clientID || list[0].Access != "write" || list[0].MayForwardOutside {
		t.Fatalf("connected %+v %v", list, err)
	}

	// Read only.
	_, readToken := e.connectProgram(t, "Reader", control.OAuthDecision{Accept: true, Access: "read", MayForwardOutside: true})
	r := e.connect(t, readToken)
	if msg := failing(t, r, "enable_mail_domain", map[string]any{"domain": "example.net"}); !strings.Contains(msg, "only read") {
		t.Fatalf("read only: %s", msg)
	}

	// Disconnecting cuts the program off at once.
	if err := e.svc.DisconnectProgram(ctx, e.admin, clientID); err != nil {
		t.Fatal(err)
	}
	res := e.mcpStatus(t, token)
	if res != http.StatusUnauthorized {
		t.Fatalf("after disconnecting: %d", res)
	}
	if err := e.svc.DisconnectProgram(ctx, e.admin, clientID); control.KindOf(err) != control.NotFound {
		t.Fatalf("twice: %v", err)
	}
	// The consent page and the list need a password session.
	if _, err := e.svc.ConnectedPrograms(ctx, e.writeActor(t)); control.KindOf(err) != control.Forbidden {
		t.Fatalf("with a token: %v", err)
	}
}

func TestOAuthRefused(t *testing.T) {
	e := newEnv(t)
	clientID := e.register(t, "Nope")
	sum := sha256.Sum256([]byte(strings.Repeat("v", 50)))
	u := e.authorize(t, clientID, base64.RawURLEncoding.EncodeToString(sum[:]), true)
	to, err := e.svc.DecideOAuthRequest(context.Background(), e.admin, u.Query().Get("request"), control.OAuthDecision{Accept: false})
	if err != nil || !strings.Contains(to, "error=access_denied") {
		t.Fatalf("refused: %s %v", to, err)
	}
	if list, _ := e.svc.ConnectedPrograms(context.Background(), e.admin); len(list) != 0 {
		t.Fatalf("connected %+v", list)
	}
	// An unknown request.
	if _, err := e.svc.PendingOAuthRequest(context.Background(), e.admin, "nope"); control.KindOf(err) != control.NotFound {
		t.Fatalf("unknown request: %v", err)
	}
	// An invalid access level.
	u = e.authorize(t, clientID, base64.RawURLEncoding.EncodeToString(sum[:]), true)
	if _, err := e.svc.DecideOAuthRequest(context.Background(), e.admin, u.Query().Get("request"), control.OAuthDecision{Accept: true, Access: "all"}); control.KindOf(err) != control.Invalid {
		t.Fatalf("access all: %v", err)
	}
}

func (e *env) mcpStatus(t *testing.T, token string) int {
	t.Helper()
	req, _ := http.NewRequest("POST", e.srv.URL+Path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func (e *env) writeActor(t *testing.T) control.Actor {
	t.Helper()
	a, err := e.svc.TokenActor(context.Background(), e.write)
	if err != nil {
		t.Fatal(err)
	}
	return a
}
