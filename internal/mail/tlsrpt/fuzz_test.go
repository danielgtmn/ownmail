package tlsrpt

import (
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

var fuzzNow = time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

// checkReports asserts what every report kept must hold, whatever the
// sender wrote: bounded, valid text, at least one policy with a domain.
func checkReports(t *testing.T, reps []config.TLSReport, err error) {
	t.Helper()
	if err != nil {
		if len(reps) != 0 {
			t.Fatalf("reports with error %v", err)
		}
		return
	}
	if len(reps) == 0 {
		t.Fatal("no reports and no error")
	}
	for _, r := range reps {
		for _, s := range []string{r.Org, r.ReportID, r.PolicyType} {
			if len(s) > maxText || !utf8.ValidString(s) {
				t.Fatalf("text not bounded: %q", s)
			}
		}
		if r.ID == "" {
			t.Fatalf("report without id: %+v", r)
		}
		if r.Domain == "" || len(r.Domain) > 253 || r.Domain != strings.ToLower(r.Domain) {
			t.Fatalf("domain %q", r.Domain)
		}
		if r.Success < 0 || r.Failure < 0 || len(r.Failures) > config.TLSReportMaxFailures {
			t.Fatalf("counts: %+v", r)
		}
		for _, f := range r.Failures {
			if f.Count < 0 || len(f.Result) > maxText || len(f.MX) > maxText || len(f.SendingIP) > maxText ||
				!utf8.ValidString(f.Result) || !utf8.ValidString(f.MX) || !utf8.ValidString(f.SendingIP) {
				t.Fatalf("failure: %+v", f)
			}
		}
		if !r.Received.Equal(fuzzNow) {
			t.Fatalf("received %v", r.Received)
		}
	}
}

// FuzzParse reads report JSON as any sender can write it.
func FuzzParse(f *testing.F) {
	f.Add([]byte(sample))
	f.Add([]byte(`{"organization-name":"x","report-id":"1","policies":[{"policy":{"policy-domain":" ."}}]}`))
	f.Add([]byte(`{"organization-name":"x","report-id":"1","policies":[{"policy":{"policy-domain":"a.test"},"summary":{"total-failure-session-count":-5}}]}`))
	f.Add([]byte(`{"organization-name":"` + strings.Repeat("ü", 150) + `","report-id":"\udc00","policies":[{"policy":{"policy-domain":"A.TEST."}}]}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`[`))
	f.Fuzz(func(t *testing.T, data []byte) {
		reps, err := Parse(data, fuzzNow)
		checkReports(t, reps, err)
	})
}

// FuzzFromMessage reads report messages as any sender can send them: MIME,
// base64, gzip.
func FuzzFromMessage(f *testing.F) {
	var gzSample bytes.Buffer
	zw := gzip.NewWriter(&gzSample)
	zw.Write([]byte(sample))
	zw.Close()
	for _, m := range []string{
		reportMessage("application/tlsrpt+gzip", "x.json.gz", gzSample.Bytes()),
		reportMessage("application/tlsrpt+json", "x.json", []byte(sample)),
		reportMessage("application/gzip", "company-x!example.org!1!2.json.gz", gzSample.Bytes()),
		reportMessage("application/octet-stream", "report.txt", []byte(sample)),
		reportMessage("application/tlsrpt+gzip", "x.json.gz", []byte("not gzip")),
		"Content-Type: application/tlsrpt+json\r\n\r\n" + sample,
		"Subject: nothing\r\n\r\nhello\r\n",
	} {
		f.Add([]byte(m))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		reps, err := FromMessage(bytes.NewReader(data), fuzzNow)
		checkReports(t, reps, err)
	})
}
