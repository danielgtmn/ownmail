// Package tlsrpt reads TLS reports (RFC 8460): what another server
// reports about its attempts to deliver mail encrypted to our domains.
//
// A report arrives as a message whose part of type
// application/tlsrpt+gzip or application/tlsrpt+json holds the JSON
// report. Everything here is untrusted input from the network: the message
// is read up to MaxMessage, the report decompressed up to MaxReport, and
// only the fields OwnMail shows are kept, cut to a sane length.
package tlsrpt

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"strings"
	"time"

	"github.com/emersion/go-message"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// Limits of a report.
const (
	// MaxMessage is how much of a message is read; reports of even large
	// senders are a few kilobytes.
	MaxMessage = 8 << 20
	// MaxReport is how large the JSON may be once decompressed.
	MaxReport = 4 << 20
	// maxParts bounds the parts looked at.
	maxParts = 20
	// maxText cuts names and ids.
	maxText = 200
)

// ErrNoReport: the message holds no report part.
var ErrNoReport = errors.New("tlsrpt: no report in the message")

// report is the JSON of RFC 8460 section 4, only the fields used.
type report struct {
	Org       string `json:"organization-name"`
	ReportID  string `json:"report-id"`
	DateRange struct {
		Start time.Time `json:"start-datetime"`
		End   time.Time `json:"end-datetime"`
	} `json:"date-range"`
	Policies []struct {
		Policy struct {
			Type   string `json:"policy-type"`
			Domain string `json:"policy-domain"`
		} `json:"policy"`
		Summary struct {
			Success int64 `json:"total-successful-session-count"`
			Failure int64 `json:"total-failure-session-count"`
		} `json:"summary"`
		Failures []struct {
			Result    string `json:"result-type"`
			SendingIP string `json:"sending-mta-ip"`
			MX        string `json:"receiving-mx-hostname"`
			Count     int64  `json:"failed-session-count"`
		} `json:"failure-details"`
	} `json:"policies"`
}

// FromMessage reads the report in a message. received is when it came.
func FromMessage(r io.Reader, received time.Time) ([]config.TLSReport, error) {
	m, err := message.Read(io.LimitReader(r, MaxMessage))
	if err != nil && !message.IsUnknownCharset(err) && !message.IsUnknownEncoding(err) {
		return nil, fmt.Errorf("tlsrpt: %w", err)
	}
	var data []byte
	parts := 0
	walkErr := m.Walk(func(_ []int, e *message.Entity, err error) error {
		if err != nil {
			return err
		}
		if parts++; parts > maxParts {
			return errors.New("tlsrpt: too many parts")
		}
		t, params, _ := mime.ParseMediaType(e.Header.Get("Content-Type"))
		gz := false
		switch t {
		case "application/tlsrpt+gzip":
			gz = true
		case "application/tlsrpt+json":
		case "application/gzip", "application/x-gzip", "application/octet-stream", "application/json":
			// Some senders use generic types; the file name tells.
			name := strings.ToLower(params["name"])
			if _, p, err := mime.ParseMediaType(e.Header.Get("Content-Disposition")); err == nil && p["filename"] != "" {
				name = strings.ToLower(p["filename"])
			}
			switch {
			case strings.HasSuffix(name, ".json.gz") || strings.HasSuffix(name, ".json.gzip"):
				gz = true
			case strings.HasSuffix(name, ".json"):
			default:
				return nil
			}
		default:
			return nil
		}
		if data != nil {
			return nil
		}
		var body io.Reader = e.Body
		if gz {
			zr, err := gzip.NewReader(e.Body)
			if err != nil {
				return fmt.Errorf("tlsrpt: %w", err)
			}
			defer zr.Close()
			body = zr
		}
		b, err := io.ReadAll(io.LimitReader(body, MaxReport+1))
		if err != nil {
			return fmt.Errorf("tlsrpt: %w", err)
		}
		if len(b) > MaxReport {
			return errors.New("tlsrpt: the report is too large")
		}
		data = b
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	if data == nil {
		return nil, ErrNoReport
	}
	return Parse(data, received)
}

// Parse reads the JSON of a report: one TLSReport per policy.
func Parse(data []byte, received time.Time) ([]config.TLSReport, error) {
	var rep report
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&rep); err != nil {
		return nil, fmt.Errorf("tlsrpt: %w", err)
	}
	if rep.Org == "" || rep.ReportID == "" || len(rep.Policies) == 0 {
		return nil, errors.New("tlsrpt: not a report")
	}
	org, rid := cut(rep.Org), cut(rep.ReportID)
	var out []config.TLSReport
	for _, p := range rep.Policies {
		domain := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(p.Policy.Domain), "."))
		if domain == "" || len(domain) > 253 {
			continue
		}
		r := config.TLSReport{
			Received:   received.UTC(),
			Org:        org,
			ReportID:   rid,
			Start:      rep.DateRange.Start.UTC(),
			End:        rep.DateRange.End.UTC(),
			Domain:     domain,
			PolicyType: cut(p.Policy.Type),
			Success:    max(p.Summary.Success, 0),
			Failure:    max(p.Summary.Failure, 0),
		}
		for _, f := range p.Failures {
			if len(r.Failures) == config.TLSReportMaxFailures {
				break
			}
			r.Failures = append(r.Failures, config.TLSReportFailure{
				Result:    cut(f.Result),
				MX:        strings.TrimSuffix(cut(f.MX), "."),
				SendingIP: cut(f.SendingIP),
				Count:     max(f.Count, 0),
			})
		}
		sum := sha256.Sum256([]byte(org + "\x00" + rid + "\x00" + domain + "\x00" + r.PolicyType))
		r.ID = hex.EncodeToString(sum[:16])
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, errors.New("tlsrpt: no policy in the report")
	}
	return out, nil
}

// cut trims s and bounds its length (by bytes, at a character boundary).
func cut(s string) string {
	s = strings.TrimSpace(strings.ToValidUTF8(s, ""))
	if len(s) <= maxText {
		return s
	}
	i := maxText
	for i > 0 && !utf8RuneStart(s[i]) {
		i--
	}
	return s[:i]
}

func utf8RuneStart(b byte) bool { return b&0xC0 != 0x80 }
