// Package lang holds the languages of the mails the server writes: the
// language a person chose (stored per admin and per mailbox, set when they
// pick one in the web interface), small catalogs of texts next to the code
// that sends them, and how sizes and dates read in each language.
//
// The web interface has its own catalogs (web/src/shared/i18n); these are
// only for what the server writes without a browser around it.
package lang

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/textcode"
)

// Tag is a language: English (the default) or German.
type Tag string

const (
	English Tag = "en"
	German  Tag = "de"
)

// Tags are the languages there are, English first.
var Tags = []Tag{English, German}

// Of is the language named by s ("de", "de-AT", "en"); English for
// anything else, also for "" (no choice made).
func Of(s string) Tag {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "de" || strings.HasPrefix(s, "de-") || strings.HasPrefix(s, "de_") {
		return German
	}
	return English
}

// Valid tells whether s names one of Tags exactly (what an API accepts).
func Valid(s string) bool {
	for _, t := range Tags {
		if string(t) == s {
			return true
		}
	}
	return false
}

// Catalog is the texts of one place: key → language → text, with values as
// {name}. Every key has every language (a test per catalog checks it with
// Check).
type Catalog map[string]map[Tag]string

// Text is the text of key in t with params (name, value, …) filled in; the
// English text when t has none.
func (c Catalog) Text(t Tag, key string, params ...string) string {
	texts, ok := c[key]
	if !ok {
		panic("lang: no text " + key)
	}
	s, ok := texts[t]
	if !ok {
		s = texts[English]
	}
	msg, _ := textcode.Fill(s, params...)
	return msg
}

// Check reports keys without a text in every language, or whose texts do
// not use the same {values}.
func (c Catalog) Check() error {
	var problems []string
	for key, texts := range c {
		want := placeholders(texts[English])
		for _, t := range Tags {
			s, ok := texts[t]
			if !ok {
				problems = append(problems, fmt.Sprintf("%s has no %s text", key, t))
				continue
			}
			if got := placeholders(s); got != want {
				problems = append(problems, fmt.Sprintf("%s in %s uses %s, in English %s", key, t, got, want))
			}
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return nil
}

// placeholders lists the {names} of s, sorted and without repeats.
func placeholders(s string) string {
	seen := map[string]bool{}
	var out []string
	for {
		i := strings.IndexByte(s, '{')
		if i < 0 {
			break
		}
		j := strings.IndexByte(s[i:], '}')
		if j < 0 {
			break
		}
		name := s[i+1 : i+j]
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
		s = s[i+j+1:]
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// Size is a size for people in t: "512 MB", "1.5 GB" ("1,5 GB" in German).
func (t Tag) Size(n int64) string {
	const kb, mb, gb = 1 << 10, 1 << 20, 1 << 30
	var s string
	switch {
	case n >= gb:
		s = strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/gb), ".0") + " GB"
	case n >= mb:
		s = strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/mb), ".0") + " MB"
	default:
		s = fmt.Sprintf("%d KB", (n+kb-1)/kb)
	}
	if t == German {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

var germanMonths = [...]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}

// Date is a day for people in t: "2 January 2006", "2. Januar 2006" (in
// UTC, like the rest of the server's mails).
func (t Tag) Date(d time.Time) string {
	d = d.UTC()
	if t == German {
		return fmt.Sprintf("%d. %s %d", d.Day(), germanMonths[d.Month()-1], d.Year())
	}
	return d.Format("2 January 2006")
}

// Plural picks one or other by n, the way t counts (both languages say
// "1 Tag", "2 Tage": one only for exactly 1).
func Plural(n int, one, other string) string {
	if n == 1 {
		return one
	}
	return other
}
