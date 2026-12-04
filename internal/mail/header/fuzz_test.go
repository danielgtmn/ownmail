package header

import (
	"bytes"
	"errors"
	"testing"
)

// FuzzRead feeds Read the start of a message as anyone on port 25 can send
// it. The fields must be the input as received: their bytes, joined, are
// the start of the input, the body offset lies within it and within max,
// and every name is one Read accepts.
func FuzzRead(f *testing.F) {
	for _, s := range []string{
		"From: a@example.org\r\nTo: b@example.org\r\nSubject: hi\r\n\r\nbody\r\n",
		"Subject: folded\r\n\tline two\r\n line three\r\n\r\n",
		"X-Name(odd): v\r\nX-\xff: w\r\n\r\n",
		"From: a\nTo: b\n\nbody",
		"no colon here\r\nFrom: a\r\n\r\n",
		" leading blank: v\r\n\r\n",
		"Name : blank before colon\r\n\r\n",
		": empty name\r\n\r\n",
		"From: a\r\n\r",
		"From: a",
		"\r\n",
		"",
	} {
		f.Add([]byte(s), int64(64))
		f.Add([]byte(s), int64(4096))
	}
	f.Fuzz(func(t *testing.T, data []byte, max int64) {
		if max < 0 || max > 1<<16 {
			max = 1 << 16
		}
		fields, off, sep, err := Read(bytes.NewReader(data), max)
		if err != nil {
			if !errors.Is(err, ErrTooLarge) {
				t.Fatalf("unexpected error %v", err)
			}
			if int64(len(data)) <= max {
				t.Fatalf("ErrTooLarge for %d bytes with max %d", len(data), max)
			}
			return
		}
		var raw []byte
		for _, fl := range fields {
			if fl.Name == "" || bytes.ContainsAny([]byte(fl.Name), ": \t\n") {
				t.Fatalf("bad field name %q", fl.Name)
			}
			if !bytes.HasPrefix(fl.Raw, []byte(fl.Name+":")) {
				t.Fatalf("field %q does not start with its name: %q", fl.Name, fl.Raw)
			}
			_ = fl.Value()
			raw = append(raw, fl.Raw...)
		}
		if !bytes.HasPrefix(data, raw) {
			t.Fatalf("fields are not the start of the input:\n%q\n%q", raw, data)
		}
		if off < int64(len(raw)) || off > int64(len(data)) || off > max {
			t.Fatalf("body offset %d (fields %d, input %d, max %d)", off, len(raw), len(data), max)
		}
		if off > int64(len(raw)) {
			// The header ended with an empty line: that is the separator.
			if !bytes.Equal(data[len(raw):off], sep) || len(bytes.TrimRight(sep, "\r\n")) != 0 {
				t.Fatalf("separator %q, input there %q", sep, data[len(raw):off])
			}
		} else if string(sep) != "\r\n" {
			t.Fatalf("separator %q without an empty line", sep)
		}
	})
}
