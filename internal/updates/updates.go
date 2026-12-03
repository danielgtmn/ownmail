// Package updates is what OwnMail and its update container share about new
// versions: reading releases from GitHub's releases API, comparing
// versions, and the files on the volume only the two share.
//
// Only releases of ownlabs-dev/ownmail count, and only the image
// ghcr.io/ownlabs-dev/ownmail pinned by the digest its release names (a
// line "Image: ghcr.io/ownlabs-dev/ownmail@sha256:…" in the release notes,
// written by .github/workflows/release.yml). Both are constants of the
// production build (source.go); a binary built with the tag e2etest may
// take them from the environment for end-to-end tests (source_e2e.go).
//
// Asking for a release sends nothing about the server: a plain GET with a
// fixed User-Agent, no version, no address, no cookies.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Time limits and sizes for the releases API.
const (
	requestTimeout = 15 * time.Second
	maxAnswer      = 1 << 20
	// MaxNotes caps the release notes kept and shown.
	MaxNotes = 20000
)

// userAgent is required by GitHub; it names the program, nothing else.
const userAgent = "OwnMail-update-check"

var releaseVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

// IsRelease tells whether v is a release version X.Y.Z (no leading v, no
// suffix).
func IsRelease(v string) bool { return releaseVersion.MatchString(v) }

// Compare compares two release versions like strings.Compare; versions
// that are not releases sort before every release.
func Compare(a, b string) int {
	pa, oka := parse(a)
	pb, okb := parse(b)
	switch {
	case !oka && !okb:
		return 0
	case !oka:
		return -1
	case !okb:
		return 1
	}
	for i := range pa {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	m := releaseVersion.FindStringSubmatch(v)
	if m == nil {
		return out, false
	}
	for i := range out {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out, true
}

// Release is a published release of OwnMail.
type Release struct {
	Version     string    `json:"version"`
	Notes       string    `json:"notes"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"published_at"`
	// Image is the image to run, pinned by digest: <repo>@sha256:<hex>.
	Image string `json:"image"`
}

// Source looks up releases. *Client is the real one; tests use fakes.
type Source interface {
	// Latest returns the newest release.
	Latest(ctx context.Context) (Release, error)
	// Release returns the release with the version X.Y.Z, or an error
	// wrapping ErrNoRelease.
	Release(ctx context.Context, version string) (Release, error)
}

// ErrNoRelease: there is no published release with that version (or none
// at all).
var ErrNoRelease = errors.New("no such release")

// Client asks the releases API of the one repository OwnMail comes from.
type Client struct {
	api, repo, page string
	http            *http.Client
}

// NewClient returns the client for OwnMail's releases (see source.go).
func NewClient() *Client {
	s := source()
	return &Client{api: s.api, repo: s.repo, page: s.page, http: &http.Client{
		Timeout: requestTimeout,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: 10 * time.Second,
			MaxIdleConns:          1,
			IdleConnTimeout:       30 * time.Second,
		},
		// The API answers directly; a redirect is not followed.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// ImageRepo is the only image repository updates come from.
func ImageRepo() string { return source().repo }

// Latest returns the newest published release that is not a pre-release.
func (c *Client) Latest(ctx context.Context) (Release, error) {
	return c.get(ctx, c.api+"/latest", "")
}

// Release returns the published release vX.Y.Z.
func (c *Client) Release(ctx context.Context, version string) (Release, error) {
	if !IsRelease(version) {
		return Release{}, fmt.Errorf("%q is not a version like 1.2.3", version)
	}
	return c.get(ctx, c.api+"/tags/v"+version, version)
}

// apiRelease is what the API answers; only these fields are read.
type apiRelease struct {
	TagName     string    `json:"tag_name"`
	Body        string    `json:"body"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
}

func (c *Client) get(ctx context.Context, url, want string) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("could not reach the release list: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return Release{}, ErrNoRelease
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return Release{}, errors.New("the release list asks to wait before the next question")
	case resp.StatusCode != http.StatusOK:
		return Release{}, fmt.Errorf("the release list answered %d", resp.StatusCode)
	}
	var r apiRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&r); err != nil {
		return Release{}, fmt.Errorf("the release list sent something unexpected: %w", err)
	}
	return c.check(r, want)
}

// check turns an answer into a Release, or says why it is not one.
func (c *Client) check(r apiRelease, want string) (Release, error) {
	version, ok := strings.CutPrefix(r.TagName, "v")
	if !ok || !IsRelease(version) {
		return Release{}, fmt.Errorf("the release %q has no version like v1.2.3", r.TagName)
	}
	if want != "" && version != want {
		return Release{}, fmt.Errorf("asked for release %s, got %s", want, version)
	}
	if r.Draft || r.Prerelease {
		return Release{}, fmt.Errorf("release %s: %w", version, ErrNoRelease)
	}
	image, err := ImageIn(r.Body, c.repo)
	if err != nil {
		return Release{}, fmt.Errorf("release %s: %w", version, err)
	}
	notes := r.Body
	if len(notes) > MaxNotes {
		notes = notes[:MaxNotes]
	}
	return Release{Version: version, Notes: notes, URL: c.page + "v" + version, PublishedAt: r.PublishedAt, Image: image}, nil
}

var digestLine = regexp.MustCompile(`(?m)^Image: (\S+)@(sha256:[0-9a-f]{64})[ \t]*\r?$`)

// ImageIn finds the image of a release in its notes: exactly one line
// "Image: <repo>@sha256:<64 hex>", and repo must be the one given.
func ImageIn(notes, repo string) (string, error) {
	found := ""
	for _, m := range digestLine.FindAllStringSubmatch(notes, -1) {
		if m[1] != repo {
			return "", fmt.Errorf("the release names the image %s, not %s", m[1], repo)
		}
		ref := m[1] + "@" + m[2]
		if found != "" && found != ref {
			return "", errors.New("the release names more than one image")
		}
		found = ref
	}
	if found == "" {
		return "", errors.New("the release names no image")
	}
	return found, nil
}
