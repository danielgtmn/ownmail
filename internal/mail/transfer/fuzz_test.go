package transfer

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"time"
)

var prepareSeeds = []string{
	"Received: from x by y; Tue, 2 Jan 2024 10:00:00 +0000\n" +
		"Authentication-Results: mail.example.net; spf=pass\n" +
		"Authentication-Results: mx.other.test; spf=fail\n" +
		"Status: RO\nX-Status: AFD\nX-Keywords: $Forwarded, Work, bad(kw\n" +
		"X-Mozilla-Status: 1009\nX-Gmail-Labels: Inbox,\"Work, old\",Important\n" +
		"Date: Mon, 1 Jan 2024 09:00:00 +0000\n" +
		"Subject: =?utf-8?q?Gr=C3=BC=C3=9Fe?=\n\nline1\nline2\r\n",
	"Subject: folded\r\n\tsecond\r\nFrom: a@b.test\r\n\r\nFrom the body\r\n>From quoted\r\nno newline at the end",
	"not a header line\nbody\n",
	"Subject: x\r\n\r\n\r\n\r\n",
	"Subject: lone\rCR\r\n\r\nbody\rmore\n",
	"",
}

// noBareLF tells whether every LF in b follows a CR.
func noBareLF(b []byte) bool {
	for i, c := range b {
		if c == '\n' && (i == 0 || b[i-1] != '\r') {
			return false
		}
	}
	return true
}

// FuzzPrepare prepares messages as an uploaded file or another server
// hands them over. What is stored has CRLF line endings and the size
// reported; preparing it again changes nothing; and exporting it with
// its flags and importing that again gives the same message and flags.
func FuzzPrepare(f *testing.F) {
	for _, s := range prepareSeeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		opts := prepOptions{host: "mail.example.net", meta: true}
		var out bytes.Buffer
		p, err := prepare(bytes.NewReader(data), &out, opts)
		if err != nil {
			if !errors.Is(err, errHeaderTooLong) {
				t.Fatalf("unexpected error %v", err)
			}
			return
		}
		stored := out.Bytes()
		if p.size != int64(len(stored)) || !noBareLF(stored) {
			t.Fatalf("size %d for %d bytes, or a bare LF: %q", p.size, len(stored), stored)
		}

		var again bytes.Buffer
		p2, err := prepare(bytes.NewReader(stored), &again, opts)
		if err != nil {
			t.Fatalf("stored message refused: %v", err)
		}
		if !bytes.Equal(again.Bytes(), stored) || !bytes.Equal(p2.key, p.key) {
			t.Fatalf("preparing again changed it:\n%q\n%q", stored, again.Bytes())
		}

		// Our export, then our import of it. A message starting with a
		// blank is left out: the export writes its Status field first, so
		// such a first line reads back as a continuation of that field and
		// goes with it. Mail always starts with a header field.
		if len(stored) > 0 && (stored[0] == ' ' || stored[0] == '\t') {
			return
		}
		var mbox bytes.Buffer
		w := bufio.NewWriter(&mbox)
		date := time.Date(2024, 1, 4, 10, 0, 0, 0, time.UTC)
		if err := WriteMboxMessage(w, bytes.NewReader(stored), date, p.flags); err != nil {
			t.Fatal(err)
		}
		w.Flush()
		mr, err := newMboxReader(context.Background(), &mbox, true)
		if err != nil {
			t.Fatalf("export not read as mbox: %v", err)
		}
		msg, err := mr.nextMessage()
		if err != nil || msg == nil {
			t.Fatalf("no message in the export: %v", err)
		}
		if !msg.from.Equal(date) {
			t.Fatalf("date %v", msg.from)
		}
		var back bytes.Buffer
		p3, err := prepare(msg, &back, opts)
		if err != nil {
			t.Fatalf("exported message refused: %v", err)
		}
		want := stored
		if len(want) > 0 && !bytes.HasSuffix(want, []byte("\r\n")) {
			want = append(slices.Clip(want), '\r', '\n')
		}
		if !bytes.Equal(back.Bytes(), want) {
			t.Fatalf("export and import changed the message:\n%q\n%q", want, back.Bytes())
		}
		if !slices.Equal(p3.flags, p.flags) {
			t.Fatalf("flags %v, after export and import %v", p.flags, p3.flags)
		}
		if next, err := mr.nextMessage(); next != nil || err != nil {
			t.Fatalf("a second message in the export (%v)", err)
		}
	})
}

// FuzzMbox splits mbox files as they are uploaded. The messages together
// are never longer than the file, and each is read to its end.
func FuzzMbox(f *testing.F) {
	f.Add([]byte("From a@b Thu Jan  4 10:00:00 2024\nSubject: one\n\nbody\n>From quoted\nFrom here on, plain text\n\n"+
		"From - Fri Jan 05 11:00:00 2024\nSubject: two\n\n\n>>From x\n"), false)
	f.Add([]byte("From 1787095557347826@xxx Tue Jan 21 06:36:06 +0000 2020\r\nX-Gmail-Labels: Inbox\r\n\r\nhi\r\n"), true)
	f.Add([]byte("From MAILER-DAEMON Thu Jan  4 10:00:00 2024\r\nStatus: RO\r\n\r\n>From x\r\n\r\n"), true)
	f.Add([]byte("From x\n"), false)
	f.Add([]byte("Subject: not mbox\n\n"), false)
	f.Fuzz(func(t *testing.T, data []byte, rd bool) {
		mr, err := newMboxReader(context.Background(), bytes.NewReader(data), rd)
		if err != nil {
			if !errors.Is(err, errNotMbox) {
				t.Fatalf("unexpected error %v", err)
			}
			return
		}
		total := 0
		for n := 0; ; n++ {
			if n > len(data) {
				t.Fatal("more messages than bytes")
			}
			msg, err := mr.nextMessage()
			if err != nil {
				t.Fatalf("reading from memory failed: %v", err)
			}
			if msg == nil {
				break
			}
			b, err := io.ReadAll(msg)
			if err != nil {
				t.Fatal(err)
			}
			total += len(b)
		}
		if total > len(data) {
			t.Fatalf("%d bytes of messages from a %d byte file", total, len(data))
		}
	})
}
