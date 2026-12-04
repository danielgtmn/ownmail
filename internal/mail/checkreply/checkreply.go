// Package checkreply reads the answer of a checking service to a test
// message of the deliverability check (#20): which authentication checks
// passed at the service.
//
// Services such as Port25's verifier answer in plain text with a summary,
// one line per check ("SPF check:          pass"); others only quote the
// Authentication-Results header they added ("spf=pass ... dkim=pass").
// Both are understood. Everything here is untrusted input from the
// network: the message is read up to MaxMessage and only the text of its
// first text part is kept, cut to config.CheckReplyMaxText.
package checkreply

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"mime"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/emersion/go-message"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// MaxMessage is how much of an answer is read.
const MaxMessage = 1 << 20

// maxParts bounds the parts looked at.
const maxParts = 20

// ErrNoText: the answer has no text part.
var ErrNoText = errors.New("checkreply: no text in the message")

var (
	// summaryRe is a summary line: "SPF check: pass", "\"iprev\" check: pass".
	summaryRe = regexp.MustCompile(`(?i)^\s*"?([a-z][a-z0-9 _-]{0,30}?)"?\s+check:\s*([a-z][a-z-]*)`)
	// resultRe is a method result of an Authentication-Results header.
	resultRe = regexp.MustCompile(`(?i)\b(spf|dkim|dmarc|iprev)=([a-z]+)\b`)
)

// FromMessage reads an answer. It returns the results found (possibly
// none) and the text.
func FromMessage(r io.Reader) (checks []config.CheckResult, text string, err error) {
	m, err := message.Read(io.LimitReader(r, MaxMessage))
	if err != nil && !message.IsUnknownCharset(err) && !message.IsUnknownEncoding(err) {
		return nil, "", fmt.Errorf("checkreply: %w", err)
	}
	found := false
	parts := 0
	walkErr := m.Walk(func(_ []int, e *message.Entity, err error) error {
		if err != nil {
			return err
		}
		if parts++; parts > maxParts {
			return errors.New("checkreply: too many parts")
		}
		if found {
			return nil
		}
		t, _, _ := mime.ParseMediaType(e.Header.Get("Content-Type"))
		if t != "" && t != "text/plain" {
			return nil
		}
		if d, _, _ := mime.ParseMediaType(e.Header.Get("Content-Disposition")); d == "attachment" {
			return nil
		}
		b, err := io.ReadAll(io.LimitReader(e.Body, MaxMessage))
		if err != nil {
			return fmt.Errorf("checkreply: %w", err)
		}
		found, text = true, string(b)
		return nil
	})
	if walkErr != nil {
		return nil, "", walkErr
	}
	if !found {
		return nil, "", ErrNoText
	}
	text = strings.ReplaceAll(strings.ToValidUTF8(text, "�"), "\r\n", "\n")
	return Parse(text), cutText(text, config.CheckReplyMaxText), nil
}

// Parse finds the results in the text of an answer: the summary lines,
// or else the methods of an Authentication-Results header. Each check
// counts once, the first time it is named.
func Parse(text string) []config.CheckResult {
	var out []config.CheckResult
	seen := map[string]bool{}
	add := func(name, result string) {
		name = strings.Join(strings.Fields(strings.ToLower(strings.ReplaceAll(name, "_", " "))), "-")
		if seen[name] || len(out) == config.CheckReplyMaxChecks {
			return
		}
		seen[name] = true
		out = append(out, config.CheckResult{Name: name, Result: strings.ToLower(result)})
	}
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 0, 4096), 64<<10)
	for sc.Scan() {
		if m := summaryRe.FindStringSubmatch(sc.Text()); m != nil {
			add(m[1], m[2])
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, m := range resultRe.FindAllStringSubmatch(text, -1) {
		add(m[1], m[2])
	}
	return out
}

// cutText bounds s to n bytes at a character boundary.
func cutText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := n
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i]
}
