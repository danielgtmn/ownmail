package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	"github.com/ownlabs-dev/ownmail/internal/control"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// newBackupEnv: OwnMail on a data directory (backups need one) with a
// mail service that can import, set up.
func newBackupEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "ownmail.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	box, err := panzerschrank.OpenKeyFile(filepath.Join(dir, panzerschrank.KeyFile))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := control.New(context.Background(), control.Config{
		Store: st, Secrets: box, Mail: &fakeTransferService{}, MXResolver: mxHere{}, Resolver: noRecords{},
		Interfaces: func() ([]netip.Addr, error) { return nil, nil }, DataDir: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := &Server{Control: svc}
	e := &env{t: t, h: srv.Handler(), srv: srv, svc: svc, st: st}
	e.setUp()
	return e
}

func localTargetBody(t *testing.T, name string) string {
	b, _ := json.Marshal(map[string]any{"name": name, "settings": map[string]string{"type": "local", "dir": t.TempDir()}})
	return string(b)
}

func TestBackupEndpoints(t *testing.T) {
	t.Parallel()
	e := newBackupEnv(t)
	rec := e.as("GET", "/api/backups", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"targets":[]`) || !strings.Contains(rec.Body.String(), `"scheduled":true`) ||
		!strings.Contains(rec.Body.String(), `"can_connect":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.do(req{method: "GET", path: "/api/backups"}); rec.Code != 401 {
		t.Fatalf("signed out: %d %s", rec.Code, rec.Body)
	}
	dir := t.TempDir()
	if rec := e.as("POST", "/api/backups/test", `{"type":"local","dir":"`+dir+`"}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"state":"empty"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("POST", "/api/backups/test", `{"type":"local","dir":"relative"}`); rec.Code != 400 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("POST", "/api/backups/test", `{"type":`); rec.Code != 400 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	rec = e.as("POST", "/api/backups/targets", `{"name":"Disk","settings":{"type":"local","dir":"`+dir+`"}}`)
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	added := decode[control.BackupTargetAdded](t, rec)
	if added.RecoveryKey == "" || added.Target.ID == "" {
		t.Fatalf("%s", rec.Body)
	}
	id := added.Target.ID
	for _, key := range []string{`"credentials_set":[]`, `"schedule":{"times":["03:00"],"alert_after_days":3}`,
		`"retention":{"last":0,"daily":7,"weekly":4,"monthly":6}`, `"next_run":`, `"last_run":null`, `"repository_id":`,
		`"restore_only":false`, `"parts":["server","mail","certificates"]`, `"requested":false`, `"request_stuck":false`,
		`"dir":"` + dir + `"`, `"type":"local"`} {
		if !strings.Contains(rec.Body.String(), key) {
			t.Errorf("answer lacks %s: %s", key, rec.Body)
		}
	}
	if rec := e.as("GET", "/api/backups", ""); !strings.Contains(rec.Body.String(), `"recovery_key_unconfirmed":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = e.as("GET", "/api/backups/recovery-key", "")
	if rec.Code != 200 || decode[map[string]string](t, rec)["recovery_key"] != added.RecoveryKey {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("POST", "/api/backups/recovery-key/confirm", ""); rec.Code != 204 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("GET", "/api/backups/recovery-key", ""); rec.Code != 404 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = e.as("POST", "/api/backups/targets", localTargetBody(t, "Disk two"))
	if rec.Code != 201 || strings.Contains(rec.Body.String(), "recovery_key\"") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	if rec := e.as("GET", "/api/backups/targets/"+id, ""); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("GET", "/api/backups/targets/nope", ""); rec.Code != 404 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("PATCH", "/api/backups/targets/"+id, `{"name":"Main"}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"name":"Main"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("PATCH", "/api/backups/targets/"+id, `{"parts":["mail"]}`); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"parts":["server","mail"]`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("PUT", "/api/backups/targets/"+id+"/schedule", `{"times":["02:30","14:30"],"alert_after_days":2}`); rec.Code != 200 ||
		!strings.Contains(rec.Body.String(), `"times":["02:30","14:30"]`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("PUT", "/api/backups/targets/"+id+"/schedule", `{"times":["2pm"]}`); rec.Code != 400 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("PUT", "/api/backups/targets/"+id+"/retention", `{"last":3,"daily":7}`); rec.Code != 200 ||
		!strings.Contains(rec.Body.String(), `"retention":{"last":3,"daily":7,"weekly":0,"monthly":0}`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("POST", "/api/backups/targets/"+id+"/test", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"state":"ours"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("GET", "/api/backups/targets/"+id+"/snapshots", ""); rec.Code != 200 || rec.Body.String() != `{"snapshots":[]}`+"\n" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// Without the backup loop the backup waits.
	rec = e.as("POST", "/api/backups/targets/"+id+"/run", "")
	if rec.Code != 202 || !strings.Contains(rec.Body.String(), `"requested":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("POST", "/api/backups/targets/"+id+"/run", ""); rec.Code != 409 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("GET", "/api/backups/targets/"+id+"/runs?limit=5", ""); rec.Code != 200 || rec.Body.String() != `{"runs":[]}`+"\n" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("GET", "/api/backups/targets/"+id+"/runs?limit=x", ""); rec.Code != 400 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	// A place with backups of another server: only with its key.
	if rec := e.as("POST", "/api/backups/targets", `{"name":"Old","restore_only":true,"recovery_key":"`+repo.NewRecoveryKey().Reveal()+
		`","settings":{"type":"local","dir":"`+dir+`"}}`); rec.Code != 400 || !strings.Contains(rec.Body.String(), "does not open") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	if rec := e.as("DELETE", "/api/backups/targets/"+id, ""); rec.Code != 204 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := e.as("DELETE", "/api/backups/targets/"+id, ""); rec.Code != 404 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

// Leaving a mailbox out of backups, and the routes of restoring one.
func TestMailboxBackupEndpoints(t *testing.T) {
	t.Parallel()
	e := newBackupEnv(t)
	wantStatus(t, e.as("PUT", "/api/settings", `{"mail_host":"mail.example.net"}`), 200, "")
	wantStatus(t, e.as("POST", "/api/mail/domains", `{"domain":"example.com"}`), 201, "")
	rec := e.as("POST", "/api/mail/domains/example.com/mailboxes", `{"local_part":"info","password":"`+newPassword()+`"}`)
	wantStatus(t, rec, 201, "")
	mid := decode[control.Mailbox](t, rec).ID

	rec = e.as("PUT", "/api/mail/mailboxes/"+mid+"/backup", `{"excluded":true}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"backup_excluded":true`) || !strings.Contains(rec.Body.String(), `"backup_exclusion_offered":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	wantStatus(t, e.as("PUT", "/api/mail/mailboxes/"+mid+"/backup", `{}`), 400, "left out of backups")
	wantStatus(t, e.as("PUT", "/api/mail/mailboxes/nope/backup", `{"excluded":false}`), 404, "")
	rec = e.as("PUT", "/api/mail/mailboxes/"+mid+"/backup", `{"excluded":false}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"backup_exclusion_offered":false`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	base := "/api/mail/domains/example.com/mailboxes/info"
	rec = e.as("GET", base+"/restore", "")
	if rec.Code != 200 || rec.Body.String() != "null\n" {
		t.Fatalf("no restore yet: %d %q", rec.Code, rec.Body)
	}
	rec = e.as("GET", base+"/backups", "")
	if rec.Code != 200 || rec.Body.String() != `{"backups":[],"unavailable":[]}`+"\n" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	wantStatus(t, e.as("POST", base+"/restore", `{"target":"t","snapshot":"20261128T030000Z-0123456789abcdef"}`), 404, "")
	wantStatus(t, e.as("POST", base+"/restore", `{"target":1}`), 400, "JSON")
	wantStatus(t, e.as("DELETE", base+"/restore", ""), 404, "")
	for _, m := range []string{"GET", "POST", "DELETE"} {
		wantStatus(t, e.as(m, "/api/mail/domains/example.com/mailboxes/nobody/restore", `{}`), 404, "")
	}
	wantStatus(t, e.as("GET", "/api/mail/domains/example.com/mailboxes/nobody/backups", ""), 404, "")
}

// Access tokens see backups and start one, and nothing else: with the
// parts, the keeping, the schedule, removing a target or leaving a mailbox
// out, a write token could make the next run prune every mail backup.
func TestBackupTokens(t *testing.T) {
	t.Parallel()
	e := newBackupEnv(t)
	wantStatus(t, e.as("PUT", "/api/settings", `{"mail_host":"mail.example.net"}`), 200, "")
	wantStatus(t, e.as("POST", "/api/mail/domains", `{"domain":"example.com"}`), 201, "")
	rec := e.as("POST", "/api/mail/domains/example.com/mailboxes", `{"local_part":"info","password":"`+newPassword()+`"}`)
	wantStatus(t, rec, 201, "")
	mid := decode[control.Mailbox](t, rec).ID
	rec = e.as("POST", "/api/backups/targets", localTargetBody(t, "Disk"))
	wantStatus(t, rec, 201, "")
	id := decode[control.BackupTargetAdded](t, rec).Target.ID

	token := func(access string) string {
		rec := e.as("POST", "/api/tokens", jsonOf("name", "t-"+access, "access", access))
		wantStatus(t, rec, 201, "")
		var v struct{ Token string }
		json.Unmarshal(rec.Body.Bytes(), &v)
		return "Bearer " + v.Token
	}
	write, read := token("write"), token("read")
	bearer := func(tok, method, path, body string) *httptest.ResponseRecorder {
		return e.do(req{method: method, path: path, body: body, headers: map[string]string{"Authorization": tok}})
	}
	tgt := "/api/backups/targets/" + id
	for _, tok := range []string{write, read} {
		for _, path := range []string{"/api/backups", tgt, tgt + "/runs", tgt + "/snapshots"} {
			wantStatus(t, bearer(tok, "GET", path, ""), 200, "")
		}
		for _, c := range []struct{ method, path, body string }{
			{"PATCH", tgt, `{"parts":["server"]}`},
			{"PATCH", tgt, `{"name":"Other"}`},
			{"PUT", tgt + "/retention", `{"last":1,"daily":0,"weekly":0,"monthly":0}`},
			{"PUT", tgt + "/schedule", `{"times":[],"alert_after_days":3}`},
			{"DELETE", tgt, ""},
			{"POST", "/api/backups/targets", localTargetBody(t, "Mine")},
			{"PUT", "/api/mail/mailboxes/" + mid + "/backup", `{"excluded":true}`},
			{"GET", "/api/backups/recovery-key", ""},
		} {
			if rec := bearer(tok, c.method, c.path, c.body); rec.Code != 403 && rec.Code != 404 {
				t.Fatalf("%s %s %s: %d %s", c.method, c.path, c.body, rec.Code, rec.Body)
			}
		}
	}
	wantStatus(t, bearer(read, "POST", tgt+"/run", ""), 403, "")
	wantStatus(t, bearer(write, "POST", tgt+"/run", ""), 202, "")
	rec = e.as("GET", tgt, "")
	if !strings.Contains(rec.Body.String(), `"parts":["server","mail","certificates"]`) || !strings.Contains(rec.Body.String(), `"name":"Disk"`) {
		t.Fatalf("changed by a token: %s", rec.Body)
	}
}
