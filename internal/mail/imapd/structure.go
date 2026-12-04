package imapd

import (
	"bufio"
	"bytes"
	"io"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	gomessage "github.com/emersion/go-message"
	"github.com/emersion/go-message/textproto"

	"github.com/ownlabs-dev/ownmail/internal/mail/msgtext"
)

// Stored messages are untrusted: anyone can send one nested thousands of
// levels deep. The library's imapserver.ExtractBodyStructure follows every
// level and reads each message/rfc822 part into memory once per level
// above it (memory and time grow with the square of the nesting). Body
// structures here are built in one streaming pass instead, with the same
// bounds as searching (msgtext.MaxDepth and msgtext.MaxParts): a multipart
// or message part nested deeper is answered as an opaque
// application/octet-stream leaf, and a multipart stops listing children
// after MaxParts parts. For every message within the bounds the answer is
// the library's.

// bodyStructure reads a message from r and returns its body structure.
func bodyStructure(r io.Reader) imap.BodyStructure {
	br := bufio.NewReader(r)
	h, _ := textproto.ReadHeader(br)
	b := structBuilder{}
	return b.build(h, br, 0)
}

type structBuilder struct {
	parts int
}

// counter counts the bytes and line feeds read through it.
type counter struct {
	r     io.Reader
	n     int64
	lines int64
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	c.lines += int64(bytes.Count(p[:n], []byte("\n")))
	return n, err
}

// drain reads r to its end and returns the bytes and lines read.
func drain(r io.Reader) *counter {
	c := &counter{r: r}
	_, _ = io.Copy(io.Discard, c)
	return c
}

func (b *structBuilder) build(raw textproto.Header, r io.Reader, depth int) imap.BodyStructure {
	b.parts++
	h := gomessage.Header{Header: raw}
	mediaType, params, _ := h.ContentType()
	primary, sub, _ := strings.Cut(mediaType, "/")
	message := mediaType == "message/rfc822" || mediaType == "message/global"
	container := primary == "multipart" || message
	if container && (depth >= msgtext.MaxDepth || b.parts >= msgtext.MaxParts) {
		c := drain(r)
		return &imap.BodyStructureSinglePart{
			Type:     "application",
			Subtype:  "octet-stream",
			ID:       h.Get("Content-Id"),
			Encoding: h.Get("Content-Transfer-Encoding"),
			Size:     uint32(c.n),
			Extended: singleExt(h),
		}
	}

	if primary == "multipart" {
		bs := &imap.BodyStructureMultiPart{Subtype: sub}
		mr := textproto.NewMultipartReader(r, params["boundary"])
		for b.parts < msgtext.MaxParts {
			part, _ := mr.NextPart()
			if part == nil {
				break
			}
			bs.Children = append(bs.Children, b.build(part.Header, part, depth+1))
		}
		bs.Extended = &imap.BodyStructureMultiPartExt{
			Params:      params,
			Disposition: disposition(h),
			Language:    language(h),
			Location:    h.Get("Content-Location"),
		}
		return bs
	}

	bs := &imap.BodyStructureSinglePart{
		Type:        primary,
		Subtype:     sub,
		Params:      params,
		ID:          h.Get("Content-Id"),
		Description: h.Get("Content-Description"),
		Encoding:    h.Get("Content-Transfer-Encoding"),
		Extended:    singleExt(h),
	}
	var c *counter
	if message {
		c = &counter{r: r}
		br := bufio.NewReader(c)
		child, _ := textproto.ReadHeader(br)
		msg := &imap.BodyStructureMessageRFC822{
			Envelope:      imapserver.ExtractEnvelope(child),
			BodyStructure: b.build(child, br, depth+1),
		}
		_, _ = io.Copy(io.Discard, c)
		msg.NumLines = c.lines
		bs.MessageRFC822 = msg
	} else {
		c = drain(r)
	}
	bs.Size = uint32(c.n)
	if primary == "text" {
		bs.Text = &imap.BodyStructureText{NumLines: c.lines}
	}
	return bs
}

func singleExt(h gomessage.Header) *imap.BodyStructureSinglePartExt {
	return &imap.BodyStructureSinglePartExt{
		Disposition: disposition(h),
		Language:    language(h),
		Location:    h.Get("Content-Location"),
	}
}

func disposition(h gomessage.Header) *imap.BodyStructureDisposition {
	disp, params, _ := h.ContentDisposition()
	if disp == "" {
		return nil
	}
	return &imap.BodyStructureDisposition{Value: disp, Params: params}
}

func language(h gomessage.Header) []string {
	v := h.Get("Content-Language")
	if v == "" {
		return nil
	}
	l := strings.Split(v, ",")
	for i, lang := range l {
		l[i] = strings.TrimSpace(lang)
	}
	return l
}

// maxSectionPath bounds the part numbers of BODY[...] and BINARY[...]: a
// section is found by opening every level of its path, and body
// structures do not list parts nested deeper (an opaque leaf at
// msgtext.MaxDepth can still be read as a whole, one number further).
const maxSectionPath = msgtext.MaxDepth + 1
