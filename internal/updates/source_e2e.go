//go:build e2etest

package updates

import (
	"log/slog"
	"os"
	"sync"
)

// End-to-end test builds only (go build -tags e2etest, Dockerfile build
// argument GO_TAGS=e2etest): the releases API and the image repository
// may come from OWNMAIL_E2E_RELEASES_API and OWNMAIL_E2E_IMAGE_REPO, so a
// test can run a fake release list and a local registry. Every check on
// what is found there stays the same. Release images are never built with
// this tag.

type releaseSource struct{ api, repo, page string }

var source = sync.OnceValue(func() releaseSource {
	s := releaseSource{
		api:  "https://api.github.com/repos/ownlabs-dev/ownmail/releases",
		repo: "ghcr.io/ownlabs-dev/ownmail",
		page: "https://github.com/ownlabs-dev/ownmail/releases/tag/",
	}
	if v := os.Getenv("OWNMAIL_E2E_RELEASES_API"); v != "" {
		s.api = v
	}
	if v := os.Getenv("OWNMAIL_E2E_IMAGE_REPO"); v != "" {
		s.repo = v
	}
	slog.Warn("end-to-end test build: releases and images come from the test setup", "releases", s.api, "image", s.repo)
	return s
})
