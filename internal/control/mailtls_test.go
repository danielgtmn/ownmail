package control

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The CA's authorizations reach autocert without the TLS-ALPN-01 challenge;
// everything else is passed on as it came.
func TestHTTP01Only(t *testing.T) {
	const authz = `{"status":"pending","identifier":{"type":"dns","value":"mx.example.net"},"challenges":[` +
		`{"type":"tls-alpn-01","url":"https://ca/chal/1","token":"a","status":"pending"},` +
		`{"type":"http-01","url":"https://ca/chal/2","token":"b","status":"pending"},` +
		`{"type":"dns-01","url":"https://ca/chal/3","token":"c","status":"pending"}]}`
	bodies := map[string]string{
		"/authz":   authz,
		"/other":   `{"status":"valid","challenges":"not a list"}`,
		"/text":    `{"challenges":[{"type":"tls-alpn-01"}]}`,
		"/invalid": `{"challenges":[`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/text" {
			w.Header().Set("Content-Type", "text/plain")
		} else {
			w.Header().Set("Content-Type", "application/json")
		}
		w.Write([]byte(bodies[r.URL.Path]))
	}))
	defer srv.Close()
	cl := &http.Client{Transport: http01Only{http.DefaultTransport}}
	get := func(path string) string {
		resp, err := cl.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.ContentLength >= 0 && resp.ContentLength != int64(len(b)) {
			t.Fatalf("%s: length %d, body %d", path, resp.ContentLength, len(b))
		}
		return string(b)
	}

	var z struct {
		Status     string `json:"status"`
		Identifier struct {
			Value string `json:"value"`
		} `json:"identifier"`
		Challenges []struct {
			Type, Token string
		} `json:"challenges"`
	}
	if err := json.Unmarshal([]byte(get("/authz")), &z); err != nil {
		t.Fatal(err)
	}
	if z.Status != "pending" || z.Identifier.Value != "mx.example.net" || len(z.Challenges) != 2 ||
		z.Challenges[0].Type != "http-01" || z.Challenges[0].Token != "b" || z.Challenges[1].Type != "dns-01" {
		t.Fatalf("authorization after filtering: %+v", z)
	}
	for _, p := range []string{"/other", "/text", "/invalid"} {
		if got := get(p); got != bodies[p] {
			t.Fatalf("%s changed: %s", p, got)
		}
	}
}
