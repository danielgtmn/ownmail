package sched

import (
	"strings"
	"testing"

	"github.com/emersion/go-ical"

	"github.com/ownlabs-dev/ownmail/internal/mail/davobj"
)

// FuzzFindReply looks for invitation replies in messages as anyone on
// port 25 can send them. A reply it finds is an iTIP REPLY from one
// lowercase address.
func FuzzFindReply(f *testing.F) {
	crlf := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n") }
	reply := crlf(strings.Replace(invitation("ACCEPTED", ""), "VERSION:2.0\n", "VERSION:2.0\nMETHOD:REPLY\n", 1))
	head := "From: Alice <Alice@Example.org>\r\nTo: friend@remote.test\r\nSubject: Accepted\r\nMIME-Version: 1.0\r\n"
	for _, m := range []string{
		head + "Content-Type: text/calendar; charset=utf-8; method=REPLY\r\n\r\n" + reply,
		head + "Content-Type: multipart/alternative; boundary=\"b\"\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nAccepted\r\n--b\r\n" +
			"Content-Type: text/calendar; method=REPLY\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
			"QkVHSU46VkNBTEVOREFSDQpNRVRIT0Q6UkVQTFkNCkVORDpWQ0FMRU5EQVINCg==\r\n--b--\r\n",
		head + "Content-Type: multipart/mixed; boundary=\"o\"\r\n\r\n--o\r\nContent-Type: multipart/alternative; boundary=\"i\"\r\n\r\n--i\r\n" +
			"Content-Type: text/calendar; method=REPLY\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n" + strings.ReplaceAll(reply, "=", "=3D") + "\r\n--i--\r\n--o--\r\n",
		head + "Content-Type: text/calendar; method=REQUEST\r\n\r\n" + crlf(invitation("NEEDS-ACTION", "")),
		"From: a@x.test, b@x.test\r\nContent-Type: text/calendar\r\n\r\n" + reply,
		"Subject: no from\r\n\r\n",
	} {
		f.Add([]byte(m))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		c, from := FindReply(strings.NewReader(string(data)), int64(len(data)))
		if c == nil {
			if from != "" {
				t.Fatalf("from %q without a reply", from)
			}
			return
		}
		if from == "" || from != strings.ToLower(from) || !strings.EqualFold(propText(c.Component, ical.PropMethod), MethodReply) {
			t.Fatalf("reply from %q, method %q", from, propText(c.Component, ical.PropMethod))
		}
		if len(davobj.EncodeCalendar(c)) == 0 {
			t.Fatal("empty calendar")
		}
	})
}
