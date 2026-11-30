package control

import (
	"context"
	"regexp"
)

// releaseVersion is a release version X.Y.Z as release.yml builds it (no
// leading v, no pre-release or build suffix).
var releaseVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

// IsRelease tells whether v is the version of a release (X.Y.Z). Anything
// else ("dev", "edge-<commit>") is a development build: it is not compared
// with releases and never offered an update.
func IsRelease(v string) bool { return releaseVersion.MatchString(v) }

// Status is what the administration shows about this OwnMail itself.
type Status struct {
	// Version is the version the binary was built as: X.Y.Z for a release,
	// "edge-<commit>" for the image from main, "dev" for a local build.
	Version string `json:"version"`
	// Development: not a release (see IsRelease).
	Development bool `json:"development"`
}

// Version is the version this binary was built as.
func (s *Service) Version() string { return s.version }

// Status returns the version of this OwnMail.
func (s *Service) Status(ctx context.Context, a Actor) (Status, error) {
	if err := needAdminRead(a); err != nil {
		return Status{}, err
	}
	return Status{Version: s.version, Development: !IsRelease(s.version)}, nil
}
