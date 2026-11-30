package webui

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
)

// Build names the built web apps: a short hash of both index files, which
// list every script and style sheet by their content-hashed names, so it
// changes whenever an app does. The API sends it with every answer; a page
// that sees a different one than it started with was loaded from an older
// OwnMail and reloads itself. "" when no app is built in.
func Build(fsys fs.FS) string {
	if fsys == nil {
		return ""
	}
	h := sha256.New()
	for _, name := range []string{indexFile, adminIndexFile} {
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return ""
		}
		h.Write(b)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}
