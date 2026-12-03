//go:build !e2etest

package updates

// The one place releases and images come from. Fixed in every build that
// is not an end-to-end test build (source_e2e.go).

type releaseSource struct{ api, repo, page string }

func source() releaseSource {
	return releaseSource{
		api:  "https://api.github.com/repos/ownlabs-dev/ownmail/releases",
		repo: "ghcr.io/ownlabs-dev/ownmail",
		page: "https://github.com/ownlabs-dev/ownmail/releases/tag/",
	}
}
