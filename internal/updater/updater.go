// Package updater is `ownmail updater`: the update container of the
// generic Docker Compose setup. It has the Docker socket and no network
// ports. OwnMail asks it for a version by writing a request file into a
// volume only the two share (internal/updates); the updater
//
//   - accepts only versions that are published releases of OwnMail and only
//     the image the release names, pinned by digest, from the one image
//     repository (internal/updates, fixed in production builds),
//   - only touches the one container carrying the label
//     dev.ownmail.updatable=<id>, <id> being its own -id that its compose
//     file sets on the ownmail service,
//   - pulls, replaces the container with one with the same settings,
//     waits for its health check, goes back to the old container if the
//     new one is not healthy, and writes a status file OwnMail shows.
package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/updates"
)

// Label marks the container the updater may replace; its value must be
// the updater's id.
const Label = "dev.ownmail.updatable"

// versionLabel is the version an OwnMail image was built as (Dockerfile).
const versionLabel = "org.opencontainers.image.version"

// composeImageLabel holds the image id Docker Compose created the
// container from; it is set to the new image so Compose sees no change.
const composeImageLabel = "com.docker.compose.image"

var validID = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,62}$`)

// ValidID tells whether id can be the updater's id.
func ValidID(id string) bool { return validID.MatchString(id) }

// Updater handles update requests. Fields left zero get defaults in Run.
type Updater struct {
	Dir      string // the shared volume
	ID       string // value of Label on the container it may replace
	Docker   Docker
	Releases updates.Source
	Repo     string // the only image repository (updates.ImageRepo)
	Version  string // this program's version, for the heartbeat

	Poll          time.Duration // how often the request file is looked for
	HealthTimeout time.Duration // how long the new container has to become healthy
	StableFor     time.Duration // without a health check: running this long counts as healthy
	StopTimeout   time.Duration // how long a container gets to stop
	Now           func() time.Time
}

func (u *Updater) defaults() {
	if u.Poll == 0 {
		u.Poll = 2 * time.Second
	}
	if u.HealthTimeout == 0 {
		u.HealthTimeout = 3 * time.Minute
	}
	if u.StableFor == 0 {
		u.StableFor = 15 * time.Second
	}
	if u.StopTimeout == 0 {
		u.StopTimeout = 40 * time.Second
	}
	if u.Now == nil {
		u.Now = time.Now
	}
}

// Run handles requests until ctx ends.
func (u *Updater) Run(ctx context.Context) error {
	u.defaults()
	if !ValidID(u.ID) {
		return fmt.Errorf("-id %q: use lower-case letters, digits, '.', '_' and '-'", u.ID)
	}
	if st, err := os.Stat(u.Dir); err != nil || !st.IsDir() {
		return fmt.Errorf("-dir %s is not a directory", u.Dir)
	}
	u.recover()
	go u.heartbeats(ctx)
	slog.Info("ownmail updater started", "version", u.Version, "dir", u.Dir, "label", Label+"="+u.ID, "image", u.Repo)
	t := time.NewTicker(u.Poll)
	defer t.Stop()
	for {
		u.Handle(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

func (u *Updater) heartbeats(ctx context.Context) {
	t := time.NewTicker(updates.HeartbeatEvery)
	defer t.Stop()
	for {
		if err := updates.WriteFile(u.Dir, updates.HeartbeatFile, updates.Heartbeat{Version: u.Version, At: u.Now().UTC()}, 0o644); err != nil {
			slog.Warn("could not write the heartbeat", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// recover marks an update that was running when the updater stopped.
func (u *Updater) recover() {
	var st updates.Status
	if err := updates.ReadFile(u.Dir, updates.StatusFile, &st); err != nil || st.State != updates.StateRunning {
		return
	}
	now := u.Now().UTC()
	st.State, st.FinishedAt = updates.StateFailed, &now
	st.Message = "The update container stopped during the update. Check on the server which containers run (docker ps -a)."
	u.write(st)
}

func (u *Updater) write(st updates.Status) {
	if err := updates.WriteFile(u.Dir, updates.StatusFile, st, 0o644); err != nil {
		slog.Error("could not write the status", "err", err)
	}
}

// Handle takes one request, if there is one, and carries it out.
func (u *Updater) Handle(ctx context.Context) {
	u.defaults()
	var req updates.Request
	err := updates.ReadFile(u.Dir, updates.RequestFile, &req)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	// Taken: whatever happens, it is not carried out twice.
	if rerr := updates.RemoveFile(u.Dir, updates.RequestFile); rerr != nil {
		slog.Error("could not remove the request; not acting on it", "err", rerr)
		return
	}
	if err != nil {
		slog.Warn("refused an update request", "err", err)
		now := u.Now().UTC()
		u.write(updates.Status{State: updates.StateFailed, Message: "The update request could not be read.", StartedAt: now, FinishedAt: &now})
		return
	}
	slog.Info("update requested", "version", req.Version)
	st := u.Update(ctx, req.Version, u.write)
	u.write(st)
	slog.Info("update finished", "version", st.Version, "from", st.From, "state", st.State, "message", st.Message)
}

// Update moves the labelled container to version and returns the final
// status; report gets the intermediate ones.
func (u *Updater) Update(ctx context.Context, version string, report func(updates.Status)) updates.Status {
	u.defaults()
	st := updates.Status{Version: version, State: updates.StateRunning, StartedAt: u.Now().UTC()}
	end := func(state, msg string) updates.Status {
		now := u.Now().UTC()
		st.State, st.Message, st.FinishedAt = state, msg, &now
		return st
	}
	fail := func(format string, args ...any) updates.Status {
		return end(updates.StateFailed, fmt.Sprintf(format, args...))
	}
	step := func(msg string) {
		st.Message = msg
		report(st)
	}

	if !updates.IsRelease(version) {
		st.Version = ""
		return fail("%q is not a version like 1.2.3.", version)
	}
	step("Checking version " + version + ".")
	rel, err := u.Releases.Release(ctx, version)
	if err != nil {
		return fail("Version %s is not a published release of OwnMail: %v.", version, err)
	}
	if !strings.HasPrefix(rel.Image, u.Repo+"@sha256:") {
		return fail("The release names the image %s, not one of %s.", rel.Image, u.Repo)
	}
	ids, err := u.Docker.Containers(ctx, Label, u.ID)
	if err != nil {
		return fail("Could not list the containers: %v.", err)
	}
	if len(ids) != 1 {
		return fail("Found %d containers marked %s=%s; there must be exactly one.", len(ids), Label, u.ID)
	}
	old, err := u.Docker.Inspect(ctx, ids[0])
	if err != nil {
		return fail("Could not read the container: %v.", err)
	}
	if !fromRepo(old.Image, u.Repo) {
		return fail("The container runs %s, not an image of %s.", old.Image, u.Repo)
	}
	oldImg, err := u.Docker.Image(ctx, old.ImageID)
	if err != nil {
		return fail("Could not read the container's image: %v.", err)
	}
	st.From = oldImg.Labels[versionLabel]
	if !updates.IsRelease(st.From) {
		return fail("The container runs a development build (%s); it is only updated by hand.", st.From)
	}
	switch c := updates.Compare(version, st.From); {
	case c == 0:
		return end(updates.StateDone, "Version "+version+" already runs.")
	case c < 0:
		return fail("Version %s is older than the running %s.", version, st.From)
	}

	step("Downloading version " + version + ".")
	if err := u.Docker.Pull(ctx, rel.Image); err != nil {
		return fail("Could not download version %s: %v.", version, err)
	}
	newImg, err := u.Docker.Image(ctx, rel.Image)
	if err != nil {
		return fail("Could not read the downloaded image: %v.", err)
	}
	if !slices.Contains(newImg.RepoDigests, rel.Image) {
		return fail("The downloaded image is not %s.", rel.Image)
	}
	if got := newImg.Labels[versionLabel]; got != version {
		return fail("The image of release %s says it is version %q.", version, got)
	}

	// The container keeps naming a moving tag (latest, 0, 0.2) when the
	// new version belongs under it; the tag then points to the new image.
	// Any other reference is replaced by the digest.
	image, retag := rel.Image, ""
	if i := strings.LastIndex(old.Image, ":"); i > 0 && old.Image[:i] == u.Repo && TagFits(old.Image[i+1:], version) {
		image, retag = old.Image, old.Image[i+1:]
	}
	body := CreateBody(old, oldImg, image, newImg.ID)

	step("Replacing the container with version " + version + ".")
	// From here on, a failure goes back to the old container, also when
	// the updater is asked to stop.
	ctx = context.WithoutCancel(ctx)
	if retag != "" {
		if err := u.Docker.Tag(ctx, rel.Image, u.Repo, retag); err != nil {
			return fail("Could not point %s at the new version: %v.", old.Image, err)
		}
	}
	back := &rollback{u: u, old: old, retag: retag}
	if err := u.Docker.Stop(ctx, old.ID, u.StopTimeout); err != nil && !isNotModified(err) {
		return back.run(st, end, fmt.Errorf("could not stop the old container: %w", err))
	}
	back.stopped = true
	if err := u.Docker.Rename(ctx, old.ID, old.Name+"-before-"+version); err != nil {
		return back.run(st, end, fmt.Errorf("could not rename the old container: %w", err))
	}
	back.renamed = true
	newID, err := u.Docker.Create(ctx, old.Name, body)
	if err != nil {
		return back.run(st, end, fmt.Errorf("could not create the new container: %w", err))
	}
	back.newID = newID
	if err := u.Docker.Start(ctx, newID); err != nil {
		return back.run(st, end, fmt.Errorf("could not start the new container: %w", err))
	}
	step("Waiting for version " + version + " to start.")
	if err := u.waitHealthy(ctx, newID); err != nil {
		return back.run(st, end, err)
	}
	if err := u.Docker.Remove(ctx, old.ID); err != nil {
		slog.Warn("could not remove the old container", "id", old.ID, "err", err)
	}
	return end(updates.StateDone, "Version "+version+" runs.")
}

func isNotModified(err error) bool {
	var ae *apiError
	return errors.As(err, &ae) && ae.Status == 304
}

// fromRepo: image is repo:tag or repo@digest.
func fromRepo(image, repo string) bool {
	rest, ok := strings.CutPrefix(image, repo)
	return ok && (strings.HasPrefix(rest, ":") || strings.HasPrefix(rest, "@")) && !strings.Contains(rest[1:], "/")
}

var majorTag, minorTag = regexp.MustCompile(`^[0-9]+$`), regexp.MustCompile(`^[0-9]+\.[0-9]+$`)

// TagFits tells whether the moving tag may point to version: latest
// always, X and X.Y when version starts with them. Exact versions, edge
// and anything else do not move.
func TagFits(tag, version string) bool {
	switch {
	case tag == "latest":
		return true
	case majorTag.MatchString(tag), minorTag.MatchString(tag):
		return strings.HasPrefix(version, tag+".")
	}
	return false
}

// CreateBody is the body for creating the new container: the old one's
// configuration with image as its image, without what the old image
// added (its labels, environment, command, health check, … come from the
// new image), the same host settings and volumes, the same networks.
func CreateBody(old Container, oldImg ImageInfo, image, newImageID string) map[string]any {
	body := map[string]any{}
	for k, v := range old.Config {
		if def, ok := oldImg.Config[k]; ok && jsonEqual(def, v) && k != "Image" {
			continue
		}
		body[k] = v
	}
	// Labels and environment entries are dropped one by one when they come
	// from the old image.
	labels := maps.Clone(old.Labels)
	for k, v := range oldImg.Labels {
		if labels[k] == v {
			delete(labels, k)
		}
	}
	if _, ok := labels[composeImageLabel]; ok {
		labels[composeImageLabel] = newImageID
	}
	body["Labels"] = labels
	var env, oldEnv []string
	_ = json.Unmarshal(old.Config["Env"], &env)
	_ = json.Unmarshal(oldImg.Config["Env"], &oldEnv)
	env = slices.DeleteFunc(env, func(e string) bool { return slices.Contains(oldEnv, e) })
	if env == nil {
		env = []string{}
	}
	body["Env"] = env
	body["Image"] = image
	// The old container's id as its host name would be a leftover.
	var hostname string
	if json.Unmarshal(old.Config["Hostname"], &hostname) == nil && len(old.ID) >= 12 && hostname == old.ID[:12] {
		delete(body, "Hostname")
	}

	host := map[string]any{}
	for k, v := range old.HostConfig {
		host[k] = v
	}
	// Volumes without a name in the settings (the image's VOLUME, no -v)
	// are passed on by their name, or the new container would start empty.
	covered := map[string]bool{}
	var binds []string
	_ = json.Unmarshal(old.HostConfig["Binds"], &binds)
	for _, b := range binds {
		parts := strings.Split(b, ":")
		if len(parts) >= 2 {
			covered[parts[1]] = true
		}
	}
	var mounts []map[string]any
	_ = json.Unmarshal(old.HostConfig["Mounts"], &mounts)
	for _, m := range mounts {
		if t, ok := m["Target"].(string); ok {
			covered[t] = true
		}
	}
	for _, m := range old.Mounts {
		if m.Type == "volume" && m.Name != "" && !covered[m.Destination] {
			mounts = append(mounts, map[string]any{"Type": "volume", "Source": m.Name, "Target": m.Destination, "ReadOnly": !m.RW})
		}
	}
	if len(mounts) > 0 {
		host["Mounts"] = mounts
	}
	body["HostConfig"] = host

	endpoints := map[string]any{}
	for name, n := range old.Networks {
		ep := map[string]any{}
		for _, k := range []string{"IPAMConfig", "Links", "DriverOpts"} {
			if v, ok := n[k]; ok && string(v) != "null" {
				ep[k] = v
			}
		}
		var aliases []string
		_ = json.Unmarshal(n["Aliases"], &aliases)
		aliases = slices.DeleteFunc(aliases, func(a string) bool { return len(old.ID) >= 12 && a == old.ID[:12] })
		if len(aliases) > 0 {
			ep["Aliases"] = aliases
		}
		endpoints[name] = ep
	}
	body["NetworkingConfig"] = map[string]any{"EndpointsConfig": endpoints}
	return body
}

func jsonEqual(a, b json.RawMessage) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	ja, _ := json.Marshal(x)
	jb, _ := json.Marshal(y)
	return string(ja) == string(jb)
}

// waitHealthy waits until the container's health check passes (or, without
// one, until it has run for StableFor).
func (u *Updater) waitHealthy(ctx context.Context, id string) error {
	deadline := u.Now().Add(u.HealthTimeout)
	var runningSince time.Time
	for {
		c, err := u.Docker.Inspect(ctx, id)
		if err != nil {
			return fmt.Errorf("could not read the new container: %w", err)
		}
		switch {
		case !c.Running:
			return fmt.Errorf("it stopped (exit code %d)", c.ExitCode)
		case c.Health == "healthy":
			return nil
		case c.Health == "unhealthy":
			return errors.New("its health check failed")
		case c.Health == "":
			if runningSince.IsZero() {
				runningSince = u.Now()
			} else if u.Now().Sub(runningSince) >= u.StableFor {
				return nil
			}
		}
		if u.Now().After(deadline) {
			return fmt.Errorf("it was not healthy within %s", u.HealthTimeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(u.Poll):
		}
	}
}

// rollback brings the old container back after a failed replacement.
type rollback struct {
	u                *Updater
	old              Container
	retag            string
	stopped, renamed bool
	newID            string
}

func (r *rollback) run(st updates.Status, end func(state, msg string) updates.Status, cause error) updates.Status {
	ctx := context.Background()
	d := r.u.Docker
	var problems []string
	if r.newID != "" {
		_ = d.Stop(ctx, r.newID, r.u.StopTimeout)
		if err := d.Remove(ctx, r.newID); err != nil && !isNotFound(err) {
			problems = append(problems, "removing the new container: "+err.Error())
		}
	}
	if r.retag != "" {
		if err := d.Tag(ctx, r.old.ImageID, r.u.Repo, r.retag); err != nil {
			problems = append(problems, "pointing "+r.old.Image+" back: "+err.Error())
		}
	}
	if r.renamed {
		if err := d.Rename(ctx, r.old.ID, r.old.Name); err != nil {
			problems = append(problems, "renaming the old container back: "+err.Error())
		}
	}
	if r.stopped || r.old.Running {
		if err := d.Start(ctx, r.old.ID); err != nil && !isNotModified(err) {
			problems = append(problems, "starting the old container: "+err.Error())
		} else if err := r.u.waitHealthy(ctx, r.old.ID); err != nil {
			problems = append(problems, "the old version after going back: "+err.Error())
		}
	}
	slog.Warn("update failed, went back", "version", st.Version, "cause", cause, "problems", problems)
	if len(problems) > 0 {
		return end(updates.StateFailed, fmt.Sprintf("Version %s did not start properly (%v), and going back to %s had problems: %s. Check the containers on the server.",
			st.Version, cause, st.From, strings.Join(problems, "; ")))
	}
	return end(updates.StateRolledBack, fmt.Sprintf("Version %s did not start properly (%v). Version %s runs again.", st.Version, cause, st.From))
}
