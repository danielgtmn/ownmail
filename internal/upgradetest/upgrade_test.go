//go:build upgrade

// Package upgradetest proves that an update keeps a server working: the
// previous release is filled with data through its real interfaces
// (TestBefore), the new build is started on the same data directory and
// checks it (TestAfter), and a backup the previous release made is restored
// with the new build and checked (TestRestored). scripts/upgrade-test.sh
// starts the containers and runs the phases; see docs/Releases.md.
//
// TestBefore talks to the previous release, so it uses only parts of the
// API that every release since 0.2 has: keep it that way, or the test
// breaks on the release it should prove.
package upgradetest

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/smtp"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

const (
	mailHost = "mail.upgrade.test"
	domain   = "example.test"
	mailbox  = "anna@" + domain
)

// env is a setting from scripts/upgrade-test.sh.
func env(t *testing.T, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		t.Skipf("%s is not set: run scripts/upgrade-test.sh", name)
	}
	return v
}

// state is what TestBefore made, for the later phases.
type state struct {
	AdminEmail, AdminPassword, TOTPSecret, LastCode string
	MailboxID, MailboxPassword, AppPassword         string
	Subject                                         string
	EventPath, EventUID                             string
	TargetID, RecoveryKey, SnapshotID               string
}

func (s *state) save(t *testing.T) {
	t.Helper()
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	file := env(t, "UPGRADE_STATE")
	if err := os.WriteFile(file, b, 0o600); err != nil {
		t.Fatal(err)
	}
	// For the restore in the script: only ids and the key, which are
	// letters, digits and dashes.
	restore := fmt.Sprintf("SNAPSHOT=%s\nOWNMAIL_BACKUP_RECOVERY_KEY=%s\n", s.SnapshotID, s.RecoveryKey)
	if err := os.WriteFile(file+".env", []byte(restore), 0o600); err != nil {
		t.Fatal(err)
	}
}

func load(t *testing.T) *state {
	t.Helper()
	b, err := os.ReadFile(env(t, "UPGRADE_STATE"))
	if err != nil {
		t.Fatal(err)
	}
	var s state
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return &s
}

func random(t *testing.T) string {
	t.Helper()
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

// totp is the RFC 6238 code (SHA-1, 6 digits, 30 s) of secret at now.
func totp(t *testing.T, secret string, now time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimRight(secret, "=")))
	if err != nil {
		t.Fatalf("authenticator secret: %v", err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(now.Unix()/30))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	n := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1_000_000)
}

// freshCode is a code that was not used before (a code is accepted once):
// it waits for the next step when the current one was used already.
func freshCode(t *testing.T, s *state) string {
	t.Helper()
	for {
		c := totp(t, s.TOTPSecret, time.Now())
		if c != s.LastCode {
			s.LastCode = c
			return c
		}
		time.Sleep(time.Second)
	}
}

// admin is a client of the administration API with a session.
type admin struct {
	t    *testing.T
	base string
	hc   *http.Client
}

func newAdmin(t *testing.T) *admin {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	return &admin{t: t, base: strings.TrimSuffix(env(t, "UPGRADE_HTTP"), "/"), hc: &http.Client{Jar: jar, Timeout: 60 * time.Second}}
}

// do sends a request and decodes the answer into out (nil: ignored); it
// fails the test unless the status is want.
func (a *admin) do(method, path string, body, out any, want int) {
	a.t.Helper()
	if got := a.try(method, path, body, out); got != want {
		a.t.Fatalf("%s %s: status %d, want %d", method, path, got, want)
	}
}

func (a *admin) try(method, path string, body, out any) int {
	a.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, a.base+path, r)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Ownmail-Request", "1")
	resp, err := a.hc.Do(req)
	if err != nil {
		a.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if out != nil && resp.StatusCode < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			a.t.Fatalf("%s %s: %v in %s", method, path, err, raw)
		}
	}
	if resp.StatusCode >= 300 {
		a.t.Logf("%s %s: %d %s", method, path, resp.StatusCode, raw)
	}
	return resp.StatusCode
}

// waitReady waits until the server answers.
func waitReady(t *testing.T, base string) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(base + "/api/setup")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("%s did not answer", base)
}

// signIn signs in with the password and a code from the authenticator.
func (a *admin) signIn(s *state) {
	a.t.Helper()
	got := a.try("POST", "/api/session", map[string]string{"email": s.AdminEmail, "password": s.AdminPassword}, nil)
	if got != http.StatusAccepted {
		a.t.Fatalf("sign-in: status %d, want 202 (a code is needed: two-factor sign-in is on)", got)
	}
	a.do("POST", "/api/session/two-factor", map[string]string{"code": freshCode(a.t, s)}, nil, http.StatusOK)
}

// waitBackup waits for the newest run of target to end and returns it.
func (a *admin) waitBackup(target string, after time.Time) (status, snapshot string) {
	a.t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		var runs struct {
			Runs []struct {
				Status     string    `json:"status"`
				SnapshotID string    `json:"snapshot_id"`
				StartedAt  time.Time `json:"started_at"`
				Error      string    `json:"error"`
			} `json:"runs"`
		}
		a.do("GET", "/api/backups/targets/"+target+"/runs", nil, &runs, http.StatusOK)
		if len(runs.Runs) > 0 && !runs.Runs[0].StartedAt.Before(after.Add(-time.Minute)) && runs.Runs[0].Status != "" {
			r := runs.Runs[0]
			if r.Status != "succeeded" {
				a.t.Fatalf("backup: %s: %s", r.Status, r.Error)
			}
			return r.Status, r.SnapshotID
		}
		time.Sleep(2 * time.Second)
	}
	a.t.Fatal("the backup did not end")
	return "", ""
}

// deliver sends a message from outside over port 25 (no TLS: the test
// certificate is self-signed).
func deliver(t *testing.T, to, subject string) {
	t.Helper()
	c, err := smtp.Dial(env(t, "UPGRADE_SMTP"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Hello("sender.upgrade.test"); err != nil {
		t.Fatal(err)
	}
	if err := c.Mail("someone@sender.upgrade.test"); err != nil {
		t.Fatal(err)
	}
	if err := c.Rcpt(to); err != nil {
		t.Fatal(err)
	}
	w, err := c.Data()
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(w, "From: someone@sender.upgrade.test\r\nTo: %s\r\nSubject: %s\r\nMessage-ID: <%s@sender.upgrade.test>\r\nDate: %s\r\n\r\nHello from before the update.\r\n",
		to, subject, random(t), time.Now().Format(time.RFC1123Z))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	c.Quit()
}

// findMail signs in over IMAP and waits until a message with subject is in
// the INBOX or Junk.
func findMail(t *testing.T, user, password, subject string) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		if hasMail(t, user, password, subject) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: no message %q", user, subject)
		}
		time.Sleep(2 * time.Second)
	}
}

func hasMail(t *testing.T, user, password, subject string) bool {
	t.Helper()
	c, err := imapclient.DialTLS(env(t, "UPGRADE_IMAPS"), &imapclient.Options{TLSConfig: &tls.Config{InsecureSkipVerify: true, ServerName: mailHost}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Login(user, password).Wait(); err != nil {
		t.Fatalf("IMAP sign-in of %s: %v", user, err)
	}
	for _, folder := range []string{"INBOX", "Junk"} {
		if _, err := c.Select(folder, nil).Wait(); err != nil {
			continue
		}
		res, err := c.Search(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Subject", Value: subject}}}, nil).Wait()
		if err == nil && len(res.AllSeqNums()) > 0 {
			return true
		}
	}
	return false
}

// dav sends a request for the mailbox to the mail service's CalDAV, as a
// reverse proxy would pass it on.
func dav(t *testing.T, method, path, user, password, body string, headers map[string]string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, strings.TrimSuffix(env(t, "UPGRADE_HTTP"), "/")+path, strings.NewReader(body))
	req.Host = mailHost
	req.Header.Set("X-Forwarded-Proto", "https")
	req.SetBasicAuth(user, password)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

// calendarPath finds the path of the mailbox's first calendar.
func calendarPath(t *testing.T, password string) string {
	t.Helper()
	home := "/dav/calendars/" + mailbox + "/"
	code, body := dav(t, "PROPFIND", home, mailbox, password,
		`<?xml version="1.0"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/></d:prop></d:propfind>`,
		map[string]string{"Depth": "1", "Content-Type": "application/xml"})
	if code != 207 {
		t.Fatalf("PROPFIND %s: %d %s", home, code, body)
	}
	for _, part := range strings.Split(body, "<d:href>")[1:] {
		href, _, _ := strings.Cut(part, "</d:href>")
		if strings.HasPrefix(href, home) && href != home && !strings.Contains(href, "~") {
			return href
		}
	}
	// Namespace prefixes differ between servers; look for any href.
	for _, part := range strings.Split(body, "href>")[1:] {
		href, _, _ := strings.Cut(part, "<")
		if strings.HasPrefix(href, home) && href != home && !strings.Contains(href, "~") {
			return href
		}
	}
	t.Fatalf("no calendar in %s", body)
	return ""
}

func event(uid string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//upgrade test//EN\r\nBEGIN:VEVENT\r\nUID:" + uid +
		"\r\nDTSTAMP:20261201T090000Z\r\nDTSTART:20270115T090000Z\r\nDTEND:20270115T100000Z\r\nSUMMARY:Made before the update\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
}

// TestBefore fills the previous release with data.
func TestBefore(t *testing.T) {
	base := strings.TrimSuffix(env(t, "UPGRADE_HTTP"), "/")
	waitReady(t, base)
	a := newAdmin(t)
	s := &state{AdminEmail: "admin@" + domain, AdminPassword: "pw-" + random(t), MailboxPassword: "pw-" + random(t),
		Subject: "before the update " + random(t)}

	a.do("POST", "/api/setup", map[string]string{"code": env(t, "UPGRADE_SETUP_CODE"), "email": s.AdminEmail, "password": s.AdminPassword}, nil, http.StatusCreated)
	var setup struct {
		Secret string `json:"secret"`
	}
	a.do("POST", "/api/session/two-factor/setup", nil, &setup, http.StatusOK)
	s.TOTPSecret = setup.Secret
	a.do("POST", "/api/session/two-factor/enable", map[string]string{"code": freshCode(t, s)}, nil, http.StatusOK)

	a.do("POST", "/api/mail/domains", map[string]string{"domain": domain}, nil, http.StatusCreated)
	a.do("POST", "/api/mail/domains/"+domain+"/activate", nil, nil, http.StatusOK)
	var box struct {
		ID string `json:"id"`
	}
	a.do("POST", "/api/mail/domains/"+domain+"/mailboxes", map[string]string{"local_part": "anna", "password": s.MailboxPassword}, &box, http.StatusCreated)
	s.MailboxID = box.ID
	var app struct {
		Password string `json:"password"`
	}
	a.do("POST", "/api/mail/mailboxes/"+box.ID+"/app-passwords", map[string]string{"name": "Phone"}, &app, http.StatusCreated)
	s.AppPassword = app.Password

	deliver(t, mailbox, s.Subject)
	findMail(t, mailbox, s.MailboxPassword, s.Subject)

	cal := calendarPath(t, s.MailboxPassword)
	s.EventUID = "upgrade-" + random(t)
	s.EventPath = cal + s.EventUID + ".ics"
	if code, body := dav(t, "PUT", s.EventPath, mailbox, s.MailboxPassword, event(s.EventUID), map[string]string{"Content-Type": "text/calendar"}); code != 201 && code != 204 {
		t.Fatalf("PUT %s: %d %s", s.EventPath, code, body)
	}

	var added struct {
		Target struct {
			ID string `json:"id"`
		} `json:"target"`
		RecoveryKey string `json:"recovery_key"`
	}
	a.do("POST", "/api/backups/targets", map[string]any{"name": "Before", "settings": map[string]string{"type": "local", "dir": env(t, "UPGRADE_BACKUP_DIR")}}, &added, http.StatusCreated)
	s.TargetID, s.RecoveryKey = added.Target.ID, added.RecoveryKey
	if s.RecoveryKey == "" {
		var k struct {
			RecoveryKey string `json:"recovery_key"`
		}
		a.do("GET", "/api/backups/recovery-key", nil, &k, http.StatusOK)
		s.RecoveryKey = k.RecoveryKey
	}
	started := time.Now()
	a.do("POST", "/api/backups/targets/"+s.TargetID+"/run", nil, nil, http.StatusAccepted)
	_, s.SnapshotID = a.waitBackup(s.TargetID, started)
	if s.SnapshotID == "" {
		t.Fatal("the backup has no id")
	}
	s.save(t)
}

// checkData checks what TestBefore made, on whichever server runs now.
func checkData(t *testing.T, a *admin, s *state) {
	t.Helper()
	a.signIn(s)
	var boxes []struct {
		Address string `json:"address"`
	}
	a.do("GET", "/api/mail/domains/"+domain+"/mailboxes", nil, &boxes, http.StatusOK)
	if len(boxes) != 1 || boxes[0].Address != mailbox {
		t.Fatalf("mailboxes %+v", boxes)
	}
	findMail(t, mailbox, s.MailboxPassword, s.Subject)
	findMail(t, mailbox, s.AppPassword, s.Subject)
	code, body := dav(t, "GET", s.EventPath, mailbox, s.MailboxPassword, "", nil)
	if code != 200 || !strings.Contains(body, "UID:"+s.EventUID) {
		t.Fatalf("GET %s: %d %s", s.EventPath, code, body)
	}
}

// TestAfter checks the data on the new build and that it keeps working.
func TestAfter(t *testing.T) {
	base := strings.TrimSuffix(env(t, "UPGRADE_HTTP"), "/")
	waitReady(t, base)
	s := load(t)
	a := newAdmin(t)
	checkData(t, a, s)

	// The previous release's backup is readable, and the new build adds
	// to the same place.
	var snaps struct {
		Snapshots []struct {
			ID string `json:"id"`
		} `json:"snapshots"`
	}
	a.do("GET", "/api/backups/targets/"+s.TargetID+"/snapshots", nil, &snaps, http.StatusOK)
	found := false
	for _, sn := range snaps.Snapshots {
		found = found || sn.ID == s.SnapshotID
	}
	if !found {
		t.Fatalf("backup %s not listed in %+v", s.SnapshotID, snaps)
	}
	// Keep both, so the previous release's backup is still there for
	// TestRestored (the default keeps one a day).
	a.do("PUT", "/api/backups/targets/"+s.TargetID+"/retention", map[string]int{"last": 10, "daily": 7, "weekly": 4, "monthly": 6}, nil, http.StatusOK)
	started := time.Now()
	a.do("POST", "/api/backups/targets/"+s.TargetID+"/run", nil, nil, http.StatusAccepted)
	a.waitBackup(s.TargetID, started)

	// New mail still arrives.
	subject := "after the update " + random(t)
	deliver(t, mailbox, subject)
	findMail(t, mailbox, s.MailboxPassword, subject)
	s.save(t)
}

// TestRestored checks a server restored with the new build from the
// backup the previous release made.
func TestRestored(t *testing.T) {
	base := strings.TrimSuffix(env(t, "UPGRADE_HTTP"), "/")
	waitReady(t, base)
	s := load(t)
	checkData(t, newAdmin(t), s)
	s.save(t)
}

func TestTOTP(t *testing.T) {
	// RFC 6238, appendix B (SHA-1; the secret "12345678901234567890").
	secret := base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))
	if got := totp(t, secret, time.Unix(59, 0)); got != "287082" {
		t.Fatalf("totp %s", got)
	}
}
