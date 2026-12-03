package backup

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// Parts of a backup to a target as people choose them per target (#9).
// Each stands for one or more parts of a snapshot (SnapshotParts).
const (
	// PartServer is the database and secret.key; always backed up.
	PartServer = "server"
	// PartMail is the mail service's data (messages, calendars, contacts).
	PartMail = "mail"
	// PartCertificates is the mail host's certificates and ACME account.
	PartCertificates = "certificates"
)

// AllParts are the parts in their order.
var AllParts = []string{PartServer, PartMail, PartCertificates}

// SnapshotParts are the parts of a snapshot each part stands for.
var SnapshotParts = map[string][]string{
	PartServer:       {DBFile, SecretKeyFile},
	PartMail:         {MailDir},
	PartCertificates: {TLSDir},
}

// MaxExcludedMailboxes limits the mailboxes one backup leaves out.
const MaxExcludedMailboxes = 10000

// NormalizeParts checks a choice of parts and returns it in order with
// PartServer added. nil (no choice made) means every part; an empty choice
// means PartServer only. Unknown names are refused in words for people.
func NormalizeParts(in []string) ([]string, error) {
	if in == nil {
		return slices.Clone(AllParts), nil
	}
	for _, p := range in {
		if !slices.Contains(AllParts, p) {
			return nil, fmt.Errorf("%q is not a part of a backup; choose from %s", truncateText(p, 40), strings.Join(AllParts, ", "))
		}
	}
	out := []string{}
	for _, p := range AllParts {
		if p == PartServer || slices.Contains(in, p) {
			out = append(out, p)
		}
	}
	return out, nil
}

// HasPart tells whether parts (nil: all) holds part.
func HasPart(parts []string, part string) bool {
	return parts == nil || slices.Contains(parts, part)
}

// Parts returns the parts of a snapshot of the data directory dataDir for
// the selection sel (as NormalizeParts takes it; nil: every part), leaving
// out the messages, calendars and contacts of the mailboxes whose storage
// ids are in exceptMailboxes. The parts read the data directory only when
// repo.Repo.Backup runs them. A missing mail or tls folder gives an empty
// part.
func Parts(dataDir string, sel []string, exceptMailboxes []string) ([]repo.Part, error) {
	sel, err := NormalizeParts(sel)
	if err != nil {
		return nil, err
	}
	if len(exceptMailboxes) > MaxExcludedMailboxes {
		return nil, errors.New("too many mailboxes to leave out")
	}
	for _, id := range exceptMailboxes {
		if !config.ValidStorageID(id) {
			return nil, fmt.Errorf("%q is not a valid storage id of a mailbox", truncateText(id, 40))
		}
	}
	except := slices.Clone(exceptMailboxes)
	parts := []repo.Part{
		{Name: DBFile, File: func(w io.Writer) error { return WriteDB(w, dataDir) }},
		{Name: SecretKeyFile, File: func(w io.Writer) error { return WriteKey(w, dataDir) }},
	}
	if slices.Contains(sel, PartMail) {
		mailDir := filepath.Join(dataDir, MailDir)
		parts = append(parts, repo.Part{Name: MailDir, Tar: func(w io.Writer) error {
			if _, err := os.Lstat(mailDir); errors.Is(err, fs.ErrNotExist) {
				return tar.NewWriter(w).Close()
			}
			return WriteMailExcept(w, mailDir, except)
		}})
	}
	if slices.Contains(sel, PartCertificates) {
		tlsDir := filepath.Join(dataDir, TLSDir)
		parts = append(parts, repo.Part{Name: TLSDir, Tar: func(w io.Writer) error {
			return WriteTree(w, tlsDir, TLSDir)
		}})
	}
	return parts, nil
}

func truncateText(s string, n int) string {
	if len(s) > n {
		s = s[:n] + "…"
	}
	return strings.ToValidUTF8(s, "")
}
