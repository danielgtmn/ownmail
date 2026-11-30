package backup

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestNormalizeParts(t *testing.T) {
	for _, tc := range []struct {
		in, want []string
		err      bool
	}{
		{in: nil, want: AllParts},
		{in: []string{}, want: []string{PartServer}},
		{in: []string{PartCertificates, PartMail}, want: []string{PartServer, PartMail, PartCertificates}},
		{in: []string{PartMail, PartServer, PartMail}, want: []string{PartServer, PartMail}},
		{in: []string{"sites"}, err: true},
		{in: []string{PartMail, ""}, err: true},
	} {
		got, err := NormalizeParts(tc.in)
		if tc.err {
			if err == nil {
				t.Errorf("NormalizeParts(%q) = %q, want an error", tc.in, got)
			}
			continue
		}
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("NormalizeParts(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	// The result is a copy: changing it does not change AllParts.
	got, _ := NormalizeParts(nil)
	got[0] = "x"
	if AllParts[0] != PartServer {
		t.Fatal("NormalizeParts returned AllParts itself")
	}
}

func TestHasPart(t *testing.T) {
	if !HasPart(nil, PartMail) || HasPart([]string{PartServer}, PartMail) || !HasPart([]string{PartServer, PartMail}, PartMail) {
		t.Fatal("HasPart")
	}
}

func TestPartsSelection(t *testing.T) {
	data := t.TempDir()
	for _, tc := range []struct {
		sel  []string
		want []string
	}{
		{nil, []string{DBFile, SecretKeyFile, MailDir, TLSDir}},
		{[]string{}, []string{DBFile, SecretKeyFile}},
		{[]string{PartMail}, []string{DBFile, SecretKeyFile, MailDir}},
		{[]string{PartCertificates}, []string{DBFile, SecretKeyFile, TLSDir}},
	} {
		parts, err := Parts(data, tc.sel, nil)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, p := range parts {
			names = append(names, p.Name)
			if (p.File == nil) == (p.Tar == nil) {
				t.Errorf("part %s: want exactly one of File and Tar", p.Name)
			}
		}
		if !slices.Equal(names, tc.want) {
			t.Errorf("Parts(%q) = %q, want %q", tc.sel, names, tc.want)
		}
	}
	// Every name is one SnapshotParts lists.
	var all []string
	for _, p := range AllParts {
		all = append(all, SnapshotParts[p]...)
	}
	if !slices.Equal(all, []string{DBFile, SecretKeyFile, MailDir, TLSDir}) {
		t.Errorf("SnapshotParts = %q", all)
	}
}

func TestPartsRefuses(t *testing.T) {
	data := t.TempDir()
	if _, err := Parts(data, []string{"sites"}, nil); err == nil {
		t.Error("an unknown part was taken")
	}
	if _, err := Parts(data, nil, []string{"../x"}); err == nil {
		t.Error("an invalid storage id was taken")
	}
	many := make([]string, MaxExcludedMailboxes+1)
	for i := range many {
		many[i] = testStorageID
	}
	if _, err := Parts(data, nil, many); err == nil {
		t.Error("too many exclusions were taken")
	}
}

// A data directory without mail and tls folders gives empty parts, not
// failures; the mail part leaves out excluded mailboxes.
func TestPartsContent(t *testing.T) {
	data := t.TempDir()
	parts, err := Parts(data, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range parts {
		if p.Tar == nil {
			continue
		}
		var buf bytes.Buffer
		if err := p.Tar(&buf); err != nil {
			t.Fatalf("part %s without its folder: %v", p.Name, err)
		}
		if _, err := tar.NewReader(&buf).Next(); err != io.EOF {
			t.Errorf("part %s without its folder is not empty: %v", p.Name, err)
		}
	}

	other := strings.Repeat("ab", 16)
	for _, id := range []string{testStorageID, other} {
		dir := filepath.Join(data, MailDir, "messages", id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "m"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(filepath.Join(data, TLSDir), 0o700)
	os.WriteFile(filepath.Join(data, TLSDir, "cert.pem"), []byte("c"), 0o600)
	parts, err = Parts(data, nil, []string{other})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, p := range parts {
		if p.Tar == nil {
			continue
		}
		var buf bytes.Buffer
		if err := p.Tar(&buf); err != nil {
			t.Fatal(err)
		}
		tr := tar.NewReader(&buf)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			names[strings.TrimSuffix(h.Name, "/")] = true
		}
	}
	for _, want := range []string{"mail/messages/" + testStorageID + "/m", "tls/cert.pem"} {
		if !names[want] {
			t.Errorf("missing %s in %v", want, names)
		}
	}
	if names["mail/messages/"+other+"/m"] {
		t.Error("an excluded mailbox was backed up")
	}
}
