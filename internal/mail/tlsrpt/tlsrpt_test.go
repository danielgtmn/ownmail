package tlsrpt

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
)

// sample is the example of RFC 8460 section 4.5, cut down.
const sample = `{
  "organization-name": "Company-X",
  "date-range": {"start-datetime": "2016-04-01T00:00:00Z", "end-datetime": "2016-04-01T23:59:59Z"},
  "contact-info": "sts-reporting@company-x.example",
  "report-id": "5065427c-23d3-47ca-b6e0-946ea0e8c4be",
  "policies": [{
    "policy": {"policy-type": "sts", "policy-string": ["version: STSv1", "mode: testing"], "policy-domain": "Example.org.", "mx-host": ["mail.example.org"]},
    "summary": {"total-successful-session-count": 5326, "total-failure-session-count": 303},
    "failure-details": [
      {"result-type": "certificate-expired", "sending-mta-ip": "2001:db8:abcd:0012::1", "receiving-mx-hostname": "mx1.mail.company-y.example.", "failed-session-count": 100},
      {"result-type": "starttls-not-supported", "sending-mta-ip": "2001:db8:abcd:0013::1", "receiving-mx-hostname": "mx2.mail.company-y.example", "failed-session-count": 200}
    ]
  }]
}`

func gz(t *testing.T, s string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	w.Write([]byte(s))
	w.Close()
	return b.Bytes()
}

func reportMessage(partType, name string, body []byte) string {
	return "From: tls-reporting@company-x.example\r\n" +
		"To: tls-reports@mail.example.org\r\n" +
		"Subject: Report Domain: example.org\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: multipart/report; report-type=\"tlsrpt\"; boundary=\"b\"\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nThis is an aggregate TLS report.\r\n" +
		"--b\r\nContent-Type: " + partType + "\r\nContent-Transfer-Encoding: base64\r\n" +
		"Content-Disposition: attachment; filename=\"" + name + "\"\r\n\r\n" +
		base64.StdEncoding.EncodeToString(body) + "\r\n--b--\r\n"
}

func TestFromMessage(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name, typ, file string
		body            []byte
	}{
		{"gzip", "application/tlsrpt+gzip", "x.json.gz", gz(t, sample)},
		{"json", "application/tlsrpt+json", "x.json", []byte(sample)},
		{"generic gzip", "application/gzip", "company-x!example.org!1!2.json.gz", gz(t, sample)},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := FromMessage(strings.NewReader(reportMessage(c.typ, c.file, c.body)), now)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 {
				t.Fatalf("got %d reports", len(got))
			}
			r := got[0]
			if r.Domain != "example.org" || r.Org != "Company-X" || r.PolicyType != "sts" || r.Success != 5326 || r.Failure != 303 {
				t.Fatalf("report: %+v", r)
			}
			if len(r.Failures) != 2 || r.Failures[0].Result != "certificate-expired" || r.Failures[0].MX != "mx1.mail.company-y.example" || r.Failures[1].Count != 200 {
				t.Fatalf("failures: %+v", r.Failures)
			}
			if r.ID == "" || !r.Received.Equal(now) || r.Start.IsZero() {
				t.Fatalf("id/times: %+v", r)
			}
		})
	}
}

func TestFromMessageRefuses(t *testing.T) {
	now := time.Now()
	if _, err := FromMessage(strings.NewReader("Subject: hi\r\n\r\nhello\r\n"), now); !errors.Is(err, ErrNoReport) {
		t.Fatalf("plain message: %v", err)
	}
	if _, err := FromMessage(strings.NewReader(reportMessage("application/tlsrpt+json", "x.json", []byte("{not json"))), now); err == nil {
		t.Fatal("broken JSON accepted")
	}
	if _, err := FromMessage(strings.NewReader(reportMessage("application/tlsrpt+json", "x.json", []byte(`{"organization-name":"x"}`))), now); err == nil {
		t.Fatal("report without id or policies accepted")
	}
	// A bomb: far more than MaxReport once decompressed.
	big := gz(t, `{"organization-name":"`+strings.Repeat("a", MaxReport+10)+`"}`)
	if _, err := FromMessage(strings.NewReader(reportMessage("application/tlsrpt+gzip", "x.json.gz", big)), now); err == nil {
		t.Fatal("oversized report accepted")
	}
}

func TestParseBounds(t *testing.T) {
	var fails []string
	for range 50 {
		fails = append(fails, `{"result-type":"validation-failure","failed-session-count":1}`)
	}
	doc := `{"organization-name":"` + strings.Repeat("ü", 300) + `","report-id":"r","date-range":{"start-datetime":"2026-12-01T00:00:00Z","end-datetime":"2026-12-01T23:59:59Z"},` +
		`"policies":[{"policy":{"policy-type":"sts","policy-domain":"example.org"},"summary":{"total-successful-session-count":-4,"total-failure-session-count":50},"failure-details":[` + strings.Join(fails, ",") + `]}]}`
	got, err := Parse([]byte(doc), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	r := got[0]
	if len(r.Org) > maxText || !strings.HasPrefix(r.Org, "ü") || strings.ContainsRune(r.Org, '�') {
		t.Fatalf("org not cut cleanly: %d bytes", len(r.Org))
	}
	if r.Success != 0 || len(r.Failures) != 20 {
		t.Fatalf("bounds: success %d, %d failures", r.Success, len(r.Failures))
	}
	// The same report again has the same id; another domain another one.
	again, _ := Parse([]byte(doc), time.Now())
	other, _ := Parse([]byte(strings.Replace(doc, "example.org", "example.net", 1)), time.Now())
	if again[0].ID != r.ID || other[0].ID == r.ID {
		t.Fatal("ids do not tell reports apart")
	}
}
