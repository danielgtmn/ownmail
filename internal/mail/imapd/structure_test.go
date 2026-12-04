package imapd

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"

	"github.com/ownlabs-dev/ownmail/internal/mail/msgtext"
)

const msgAttached = "From: dan@sender.test\r\n" +
	"Subject: Forward\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=outer\r\n" +
	"Content-Language: de, en\r\n" +
	"\r\n" +
	"preamble\r\n" +
	"--outer\r\n" +
	"Content-Type: multipart/alternative; boundary=alt\r\n" +
	"\r\n" +
	"--alt\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"Content-Transfer-Encoding: quoted-printable\r\n" +
	"\r\n" +
	"Hallo =C3=BC\r\nzweite Zeile\r\n" +
	"--alt\r\n" +
	"Content-Type: text/html\r\n" +
	"Content-Id: <h@x>\r\n" +
	"Content-Description: html version\r\n" +
	"\r\n" +
	"<p>Hallo</p>\r\n" +
	"--alt--\r\n" +
	"--outer\r\n" +
	"Content-Type: message/rfc822\r\n" +
	"Content-Disposition: attachment; filename=fwd.eml\r\n" +
	"\r\n" +
	"From: eve@sender.test\r\n" +
	"To: dan@sender.test\r\n" +
	"Subject: Inner\r\n" +
	"Content-Type: multipart/mixed; boundary=in\r\n" +
	"\r\n" +
	"--in\r\n" +
	"Content-Type: text/plain\r\n" +
	"\r\n" +
	"inner text\r\n" +
	"--in\r\n" +
	"Content-Type: message/rfc822\r\n" +
	"\r\n" +
	"Subject: innermost\r\n" +
	"\r\n" +
	"deepest\r\n" +
	"--in--\r\n" +
	"\r\n" +
	"--outer\r\n" +
	"Content-Type: application/pdf; name=a.pdf\r\n" +
	"Content-Disposition: inline\r\n" +
	"Content-Location: http://example.org/a.pdf\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	"JVBERi0=\r\n" +
	"--outer--\r\n" +
	"epilogue\r\n"

// For ordinary messages the body structure is exactly the library's.
func TestBodyStructureMatchesLibrary(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"plain":     msg1,
		"multipart": msg2,
		"attached":  msgAttached,
		"rfc822":    deepRFC822(3),
		"no header": "\r\nbody only\r\n",
		"empty":     "",
		"broken":    "Content-Type: multipart/mixed; boundary=x\r\n\r\n--x\r\nContent-Type: text/plain\r\n\r\nno end",
	} {
		want := imapserver.ExtractBodyStructure(strings.NewReader(raw))
		got := bodyStructure(strings.NewReader(raw))
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %#v\nwant %#v", name, got, want)
		}
	}
}

// deepRFC822 nests a text part in depth message/rfc822 parts.
func deepRFC822(depth int) string {
	return "From: x@sender.test\r\nSubject: deep\r\n" +
		strings.Repeat("Content-Type: message/rfc822\r\n\r\n", depth) +
		"Content-Type: text/plain\r\n\r\ninnermost\r\n"
}

// deepMultipart nests a text part in depth multipart parts.
func deepMultipart(depth int) string {
	var b strings.Builder
	b.WriteString("From: x@sender.test\r\nSubject: deep\r\n")
	for i := range depth {
		b.WriteString("Content-Type: multipart/mixed; boundary=b" + strconv.Itoa(i) + "\r\n\r\n--b" + strconv.Itoa(i) + "\r\n")
	}
	b.WriteString("Content-Type: text/plain\r\n\r\ninnermost\r\n")
	for i := depth - 1; i >= 0; i-- {
		b.WriteString("--b" + strconv.Itoa(i) + "--\r\n")
	}
	return b.String()
}

// depthOf returns how many levels a body structure has and its deepest
// part.
func depthOf(bs imap.BodyStructure) (int, imap.BodyStructure) {
	switch v := bs.(type) {
	case *imap.BodyStructureMultiPart:
		best, leaf := 0, bs
		for _, c := range v.Children {
			if d, l := depthOf(c); d > best {
				best, leaf = d, l
			}
		}
		return best + 1, leaf
	case *imap.BodyStructureSinglePart:
		if v.MessageRFC822 != nil {
			d, l := depthOf(v.MessageRFC822.BodyStructure)
			return d + 1, l
		}
	}
	return 1, bs
}

// A message nested far deeper than msgtext.MaxDepth gets a bounded body
// structure (the deepest container answered as an opaque leaf), and
// sections nested deeper are not opened.
func TestFetchDeepNesting(t *testing.T) {
	t.Parallel()
	e := start(t)
	const depth = 60
	e.deliver("INBOX", deepRFC822(depth))
	e.deliver("INBOX", deepMultipart(depth))
	c, _ := e.login()
	if _, err := c.Select("INBOX", nil).Wait(); err != nil {
		t.Fatal(err)
	}
	long := make([]int, depth)
	for i := range long {
		long[i] = 1
	}
	section := &imap.FetchItemBodySection{Peek: true, Part: long}
	msgs, err := c.Fetch(imap.SeqSetNum(1, 2), &imap.FetchOptions{
		BodyStructure: &imap.FetchItemBodyStructure{Extended: true},
		BodySection:   []*imap.FetchItemBodySection{section},
	}).Collect()
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 {
		t.Fatalf("got %d messages", len(msgs))
	}
	for i, m := range msgs {
		d, leaf := depthOf(m.BodyStructure)
		if d != msgtext.MaxDepth+1 {
			t.Errorf("message %d: structure depth %d, want %d", i+1, d, msgtext.MaxDepth+1)
		}
		if sp, ok := leaf.(*imap.BodyStructureSinglePart); !ok || sp.Type != "application" || sp.Subtype != "octet-stream" || sp.Size == 0 {
			t.Errorf("message %d: deepest part %#v", i+1, leaf)
		}
		if got := m.FindBodySection(section); len(got) != 0 {
			t.Errorf("message %d: section beyond the bound gave %q", i+1, got)
		}
	}

	// A section within the bound still answers.
	near := &imap.FetchItemBodySection{Peek: true, Part: []int{1, 1, 1}, Specifier: imap.PartSpecifierText}
	msgs, err = c.Fetch(imap.SeqSetNum(1), &imap.FetchOptions{BodySection: []*imap.FetchItemBodySection{near}}).Collect()
	if err != nil || len(msgs) != 1 || len(msgs[0].FindBodySection(near)) == 0 {
		t.Errorf("near section %v %v", msgs, err)
	}
}

// A multipart lists at most msgtext.MaxParts parts.
func TestBodyStructurePartLimit(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("Content-Type: multipart/mixed; boundary=b\r\n\r\n")
	for range msgtext.MaxParts + 100 {
		b.WriteString("--b\r\nContent-Type: text/plain\r\n\r\nx\r\n")
	}
	b.WriteString("--b--\r\n")
	mp, ok := bodyStructure(strings.NewReader(b.String())).(*imap.BodyStructureMultiPart)
	if !ok || len(mp.Children) != msgtext.MaxParts-1 {
		t.Fatalf("got %T with %d children", mp, len(mp.Children))
	}
}
