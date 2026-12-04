package control

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/updates"
)

// Updates: OwnMail looks for a new release every 6 hours (unless turned
// off, and never for a development build) and can move to it in one of
// three ways, chosen in the settings ("How this server updates"):
//
//	container  the update container of the generic Docker Compose setup
//	           (`ownmail updater`, -updates-dir shared with it): a request
//	           file it acts on, a status file it reports in
//	hook       a deploy hook (Coolify's deploy webhook or similar): a URL
//	           OwnMail calls with an optional token; the platform pulls the
//	           moving image tag again
//	manual     a notice with instructions only
//
// Only administrators signed in with a password start an update or change
// how it is done; access tokens may read the state.

// Update methods.
const (
	UpdateContainer = "container"
	UpdateHook      = "hook"
	UpdateManual    = "manual"
)

// Keys of the settings table.
const (
	keyUpdateCheck     = "update_check" // "off" or unset
	keyUpdateMethod    = "update_method"
	keyUpdateHookURL   = "update_hook_url"
	keyUpdateHookToken = "update_hook_token" // sealed, base64
	keyUpdateLast      = "update_last"       // JSON of the last hook update (UpdateResult)
	keyUpdateLatest    = "update_latest"     // JSON of the last answer (latestState), kept across restarts
)

// updateHookTokenPurpose seals the deploy hook's token. Part of the stored
// format: never change it.
const updateHookTokenPurpose = "ownmail update hook token"

const (
	updateCheckEvery = 6 * time.Hour
	// updateFirstCheck: the first check after the start, so a restart loop
	// does not ask every few seconds.
	updateFirstCheck = time.Minute
	// manualCheckGap: "Check now" asks at most this often.
	manualCheckGap  = 30 * time.Second
	hookTimeout     = 15 * time.Second
	maxHookURL      = 2048
	maxHookToken    = 4096
	updateCheckTime = 20 * time.Second
)

// updateState is the cached answer of the release list.
type updateState struct {
	mu        sync.Mutex
	latest    *updates.Release
	checkedAt time.Time
	checkErr  string
	lastAsk   time.Time
	// checking serializes checks.
	checking sync.Mutex
}

// latestState is the last answer of the release list as stored.
type latestState struct {
	Release   *updates.Release `json:"release"`
	CheckedAt time.Time        `json:"checked_at"`
}

// ReleaseInfo is a release as the administration shows it.
type ReleaseInfo struct {
	Version     string    `json:"version"`
	Notes       string    `json:"notes"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"published_at"`
}

// UpdateResult is how the last update went.
type UpdateResult struct {
	Version string `json:"version"`
	From    string `json:"from,omitempty"`
	// State: "requested" (handed to the update container or the deploy
	// hook, not done yet), "running", "done", "failed", "rolled_back".
	State      string     `json:"state"`
	Message    string     `json:"message"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Method     string     `json:"method"`
}

// UpdateStateRequested: handed over, not started or not confirmed yet.
const UpdateStateRequested = "requested"

// UpdateInfo is everything the update settings page shows.
type UpdateInfo struct {
	Version     string `json:"version"`
	Development bool   `json:"development"`
	// CheckEnabled: looking for new versions is on. CheckLocked: turned off
	// when the server was started (-update-check=false).
	CheckEnabled bool         `json:"check_enabled"`
	CheckLocked  bool         `json:"check_locked"`
	CheckedAt    *time.Time   `json:"checked_at"`
	CheckError   string       `json:"check_error"`
	Latest       *ReleaseInfo `json:"latest"`
	// Available: Latest is newer than this version, which is a release.
	Available bool `json:"available"`
	// Method is how this server updates; Methods those that can be chosen.
	Method  string   `json:"method"`
	Methods []string `json:"methods"`
	// UpdaterSeen is the update container's last sign of life; UpdaterRunning
	// tells whether it is recent.
	UpdaterSeen    *time.Time `json:"updater_seen"`
	UpdaterRunning bool       `json:"updater_running"`
	HookURL        string     `json:"hook_url"`
	HookToken      bool       `json:"hook_token"`
	// Last is how the last update went; InProgress while one runs.
	Last       *UpdateResult `json:"last"`
	InProgress bool          `json:"in_progress"`
}

// UpdateSettingsUpdate changes how updates work; nil fields stay.
type UpdateSettingsUpdate struct {
	Check     *bool
	Method    *string
	HookURL   *string
	HookToken *string // "" removes it
}

func (s *Service) development() bool { return !updates.IsRelease(s.version) }

func (s *Service) checkEnabled(m map[string]string) bool {
	return !s.opts.UpdateCheckOff && m[keyUpdateCheck] != "off"
}

// updateMethod is the chosen method, or the default: the update container
// when it is set up, else by hand.
func (s *Service) updateMethod(m map[string]string) string {
	switch v := m[keyUpdateMethod]; v {
	case UpdateContainer:
		if s.opts.UpdatesDir != "" {
			return v
		}
	case UpdateHook, UpdateManual:
		return v
	}
	if s.opts.UpdatesDir != "" {
		return UpdateContainer
	}
	return UpdateManual
}

func (s *Service) updateMethods() []string {
	if s.opts.UpdatesDir != "" {
		return []string{UpdateContainer, UpdateHook, UpdateManual}
	}
	return []string{UpdateHook, UpdateManual}
}

// Updates returns the update state.
func (s *Service) Updates(ctx context.Context, a Actor) (UpdateInfo, error) {
	if err := needAdminRead(a); err != nil {
		return UpdateInfo{}, err
	}
	m, err := s.store.Settings(ctx)
	if err != nil {
		return UpdateInfo{}, storeError(err)
	}
	v := s.updateInfo(m)
	if a.Via != ViaSession {
		// Some platforms put a secret into the hook's address itself; only
		// people signed in with a password see more than where it goes.
		v.HookURL = hookSite(v.HookURL)
	}
	return v, nil
}

// hookSite is the scheme and host of a deploy hook's address, without its
// path and query, where some platforms keep a secret. "" stays "".
func hookSite(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func (s *Service) updateInfo(m map[string]string) UpdateInfo {
	v := UpdateInfo{
		Version:      s.version,
		Development:  s.development(),
		CheckEnabled: s.checkEnabled(m),
		CheckLocked:  s.opts.UpdateCheckOff,
		Method:       s.updateMethod(m),
		Methods:      s.updateMethods(),
		HookURL:      m[keyUpdateHookURL],
		HookToken:    m[keyUpdateHookToken] != "",
	}
	s.updates.mu.Lock()
	if s.updates.checkedAt.IsZero() && m[keyUpdateLatest] != "" {
		// The answer from before the last restart.
		var st latestState
		if json.Unmarshal([]byte(m[keyUpdateLatest]), &st) == nil && (st.Release == nil || updates.IsRelease(st.Release.Version)) {
			s.updates.latest, s.updates.checkedAt = st.Release, st.CheckedAt
		}
	}
	if !s.updates.checkedAt.IsZero() {
		at := s.updates.checkedAt
		v.CheckedAt = &at
	}
	v.CheckError = s.updates.checkErr
	if r := s.updates.latest; r != nil {
		v.Latest = &ReleaseInfo{Version: r.Version, Notes: r.Notes, URL: r.URL, PublishedAt: r.PublishedAt}
	}
	s.updates.mu.Unlock()
	v.Available = !v.Development && v.Latest != nil && updates.Compare(v.Latest.Version, s.version) > 0
	if dir := s.opts.UpdatesDir; dir != "" {
		var hb updates.Heartbeat
		if err := updates.ReadFile(dir, updates.HeartbeatFile, &hb); err == nil && !hb.At.IsZero() {
			at := hb.At
			v.UpdaterSeen = &at
			v.UpdaterRunning = s.now().Sub(at) < updates.HeartbeatStale
		}
	}
	v.Last = s.lastUpdate(m)
	v.InProgress = s.underWay(v.Last)
	return v
}

// updateUnderWay: how long a requested or running update counts as under
// way; after it, a new one may be started (the update container or the
// platform behind the deploy hook may have lost it).
const updateUnderWay = 15 * time.Minute

func (s *Service) underWay(last *UpdateResult) bool {
	return last != nil && (last.State == UpdateStateRequested || last.State == updates.StateRunning) &&
		s.now().Sub(last.StartedAt) < updateUnderWay
}

// lastUpdate: the newer of the update container's report (or its pending
// request) and the last hook call.
func (s *Service) lastUpdate(m map[string]string) *UpdateResult {
	var out *UpdateResult
	if dir := s.opts.UpdatesDir; dir != "" {
		var req updates.Request
		if err := updates.ReadFile(dir, updates.RequestFile, &req); err == nil {
			var at time.Time
			if st, err := fileTime(dir, updates.RequestFile); err == nil {
				at = st
			}
			out = &UpdateResult{Version: req.Version, From: s.version, State: UpdateStateRequested, Method: UpdateContainer,
				Message: "Waiting for the update container to start the update.", StartedAt: at}
		} else {
			var st updates.Status
			if err := updates.ReadFile(dir, updates.StatusFile, &st); err == nil {
				out = &UpdateResult{Version: st.Version, From: st.From, State: st.State, Message: st.Message,
					StartedAt: st.StartedAt, FinishedAt: st.FinishedAt, Method: UpdateContainer}
			}
		}
	}
	if raw := m[keyUpdateLast]; raw != "" {
		var hook UpdateResult
		if json.Unmarshal([]byte(raw), &hook) == nil && (out == nil || hook.StartedAt.After(out.StartedAt)) {
			// The platform has done it once this version runs.
			if hook.State == UpdateStateRequested && updates.Compare(s.version, hook.Version) >= 0 {
				hook.State = updates.StateDone
				hook.Message = "Version " + hook.Version + " runs."
			}
			out = &hook
		}
	}
	return out
}

func fileTime(dir, name string) (time.Time, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return time.Time{}, err
	}
	defer root.Close()
	st, err := root.Stat(name)
	if err != nil {
		return time.Time{}, err
	}
	return st.ModTime().UTC(), nil
}

// CheckForUpdates asks the release list now ("Check now").
func (s *Service) CheckForUpdates(ctx context.Context, a Actor) (UpdateInfo, error) {
	if err := needAdmin(a); err != nil {
		return UpdateInfo{}, err
	}
	m, err := s.store.Settings(ctx)
	if err != nil {
		return UpdateInfo{}, storeError(err)
	}
	switch {
	case s.development():
		return UpdateInfo{}, coded(Conflict, "dev_build_no_updates", "this is a development build; new versions are not looked for")
	case !s.checkEnabled(m):
		return UpdateInfo{}, coded(Conflict, "update_check_off", "looking for new versions is turned off")
	}
	s.updates.mu.Lock()
	recent := s.now().Sub(s.updates.lastAsk) < manualCheckGap
	s.updates.mu.Unlock()
	if !recent {
		s.checkNow(ctx)
	}
	return s.updateInfo(m), nil
}

// checkNow asks the release list for the newest release and keeps the
// answer.
func (s *Service) checkNow(ctx context.Context) {
	if s.releases == nil {
		return
	}
	s.updates.checking.Lock()
	defer s.updates.checking.Unlock()
	s.updates.mu.Lock()
	s.updates.lastAsk = s.now()
	s.updates.mu.Unlock()
	cctx, cancel := context.WithTimeout(ctx, updateCheckTime)
	defer cancel()
	r, err := s.releases.Latest(cctx)
	s.updates.mu.Lock()
	now := s.now().UTC()
	s.updates.checkedAt = now
	var keep *updates.Release
	switch {
	case errors.Is(err, updates.ErrNoRelease):
		s.updates.latest, s.updates.checkErr = nil, ""
	case err != nil:
		s.updates.checkErr = "Could not look for new versions: " + err.Error()
		s.updates.mu.Unlock()
		slog.Warn("could not look for new versions", "err", err)
		return
	default:
		keep = &r
		s.updates.latest, s.updates.checkErr = keep, ""
	}
	s.updates.mu.Unlock()
	if keep != nil && updates.Compare(keep.Version, s.version) > 0 {
		slog.Info("a new version of OwnMail is available", "version", keep.Version, "running", s.version)
	}
	b, _ := json.Marshal(latestState{Release: keep, CheckedAt: now})
	if err := s.store.PutSettings(context.WithoutCancel(ctx), map[string]string{keyUpdateLatest: string(b)}); err != nil {
		slog.Warn("could not keep the answer of the release list", "err", err)
	}
}

// runUpdateChecks looks for new versions every updateCheckEvery.
func (s *Service) runUpdateChecks(ctx context.Context) {
	if s.releases == nil || s.development() {
		return
	}
	wait := updateFirstCheck
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = updateCheckEvery
		m, err := s.store.Settings(ctx)
		if err != nil || !s.checkEnabled(m) {
			continue
		}
		s.checkNow(ctx)
	}
}

// UpdateUpdateSettings changes how updates work.
func (s *Service) UpdateUpdateSettings(ctx context.Context, a Actor, u UpdateSettingsUpdate) (UpdateInfo, error) {
	if err := needAdmin(a); err != nil {
		return UpdateInfo{}, err
	}
	if err := needSession(a, "changing how OwnMail updates"); err != nil {
		return UpdateInfo{}, err
	}
	s.settingsWrite.Lock()
	defer s.settingsWrite.Unlock()
	m, err := s.store.Settings(ctx)
	if err != nil {
		return UpdateInfo{}, storeError(err)
	}
	values := map[string]string{}
	var changed []string
	if u.Check != nil {
		if s.opts.UpdateCheckOff && *u.Check {
			return UpdateInfo{}, lockedError("-update-check=false")
		}
		v := ""
		if !*u.Check {
			v = "off"
		}
		if v != m[keyUpdateCheck] {
			values[keyUpdateCheck] = v
			changed = append(changed, map[bool]string{true: "looks for new versions", false: "does not look for new versions"}[*u.Check])
		}
	}
	hookURL := m[keyUpdateHookURL]
	if u.HookURL != nil {
		v, err := validHookURL(*u.HookURL)
		if err != nil {
			return UpdateInfo{}, err
		}
		if v != hookURL {
			values[keyUpdateHookURL], hookURL = v, v
			changed = append(changed, "deploy hook "+orRemoved(hookSite(v)))
		}
	}
	if u.HookToken != nil {
		t := strings.TrimSpace(*u.HookToken)
		if len(t) > maxHookToken || strings.ContainsFunc(t, func(r rune) bool { return r < 0x21 || r == 0x7f }) {
			return UpdateInfo{}, coded(Invalid, "hook_token_invalid", "the token must be one line of at most {max} characters without spaces", "max", strconv.Itoa(maxHookToken))
		}
		if t == "" {
			if m[keyUpdateHookToken] != "" {
				values[keyUpdateHookToken] = ""
				changed = append(changed, "deploy hook token removed")
			}
		} else {
			values[keyUpdateHookToken] = base64.StdEncoding.EncodeToString(s.secrets.Seal([]byte(t), updateHookTokenPurpose))
			changed = append(changed, "deploy hook token changed")
		}
	}
	// The saved token was meant for the site of the saved address: it is
	// never sent to another one. A new site needs the token entered again
	// (or removed); removing the address removes the token with it.
	if m[keyUpdateHookToken] != "" && u.HookToken == nil && hookSite(hookURL) != hookSite(m[keyUpdateHookURL]) {
		if hookURL != "" {
			return UpdateInfo{}, coded(Invalid, "hook_token_again", "the deploy hook's address goes to another site now: enter the token for it again, or remove the saved token")
		}
		values[keyUpdateHookToken] = ""
		changed = append(changed, "deploy hook token removed")
	}
	if u.Method != nil {
		method := *u.Method
		switch method {
		case UpdateContainer:
			if s.opts.UpdatesDir == "" {
				return UpdateInfo{}, coded(Conflict, "no_update_container", "this server has no update container; see the instructions for setting one up")
			}
		case UpdateHook:
			if hookURL == "" {
				return UpdateInfo{}, coded(Invalid, "hook_address_needed", "enter the address of the deploy hook")
			}
		case UpdateManual:
		default:
			return UpdateInfo{}, errorf(Invalid, "unknown way of updating %q (container, hook or manual)", method)
		}
		if method != s.updateMethod(m) || m[keyUpdateMethod] == "" {
			values[keyUpdateMethod] = method
			if method != s.updateMethod(m) {
				changed = append(changed, "updates "+map[string]string{UpdateContainer: "with the update container", UpdateHook: "with the deploy hook", UpdateManual: "by hand"}[method])
			}
		}
	} else if s.updateMethod(m) == UpdateHook && hookURL == "" {
		return UpdateInfo{}, coded(Invalid, "hook_in_use", "the deploy hook is in use; choose another way of updating before removing its address")
	}
	if len(values) > 0 {
		if err := s.store.PutSettings(ctx, values); err != nil {
			return UpdateInfo{}, storeError(err)
		}
		if len(changed) > 0 {
			s.record(ctx, a, "settings.updates", "", strings.Join(changed, "; "))
		}
		for k, v := range values {
			if v == "" {
				delete(m, k)
			} else {
				m[k] = v
			}
		}
	}
	return s.updateInfo(m), nil
}

// validHookURL: empty, or an http(s) URL without user and password (the
// token goes in its own field) and without a fragment.
func validHookURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || len(raw) > maxHookURL || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Hostname() == "" ||
		u.User != nil || u.Fragment != "" || strings.ContainsAny(raw, " \t\r\n") {
		return "", coded(Invalid, "hook_address_form", "enter the deploy hook's full address, starting with https://, without a user name or password")
	}
	return u.String(), nil
}

// UpdateNow starts the update to version.
func (s *Service) UpdateNow(ctx context.Context, a Actor, version string) (UpdateInfo, error) {
	if err := needAdmin(a); err != nil {
		return UpdateInfo{}, err
	}
	if err := needSession(a, "updating OwnMail"); err != nil {
		return UpdateInfo{}, err
	}
	if s.development() {
		return UpdateInfo{}, coded(Conflict, "dev_build_by_hand", "this is a development build; update it by hand")
	}
	if !updates.IsRelease(version) {
		return UpdateInfo{}, coded(Invalid, "version_invalid", `"{version}" is not a version like 1.2.3`, "version", version)
	}
	if updates.Compare(version, s.version) <= 0 {
		return UpdateInfo{}, coded(Conflict, "version_not_newer", "version {version} is not newer than the running {running}", "version", version, "running", s.version)
	}
	if s.releases == nil {
		return UpdateInfo{}, coded(Unavailable, "no_release_lookup", "this server cannot look up releases")
	}
	s.settingsWrite.Lock()
	defer s.settingsWrite.Unlock()
	m, err := s.store.Settings(ctx)
	if err != nil {
		return UpdateInfo{}, storeError(err)
	}
	if last := s.lastUpdate(m); s.underWay(last) {
		return UpdateInfo{}, coded(Conflict, "update_running", "an update to version {version} is already under way", "version", last.Version)
	}
	method := s.updateMethod(m)
	if method == UpdateManual {
		return UpdateInfo{}, coded(Conflict, "updated_by_hand", "this server is updated by hand; follow the instructions on this page")
	}
	cctx, cancel := context.WithTimeout(ctx, updateCheckTime)
	rel, err := s.releases.Release(cctx, version)
	cancel()
	if errors.Is(err, updates.ErrNoRelease) {
		return UpdateInfo{}, coded(NotFound, "version_not_released", "version {version} is not a published release of OwnMail", "version", version)
	} else if err != nil {
		return UpdateInfo{}, &Error{Kind: Unavailable, Msg: "could not look up version " + version + ": " + err.Error(), Err: err}
	}

	switch method {
	case UpdateContainer:
		info := s.updateInfo(m)
		if !info.UpdaterRunning {
			return UpdateInfo{}, coded(Unavailable, "update_container_down", "the update container is not running; start it on the server (docker compose up -d)")
		}
		if err := updates.WriteFile(s.opts.UpdatesDir, updates.RequestFile, updates.Request{Version: rel.Version}, 0o660); err != nil {
			return UpdateInfo{}, fmt.Errorf("writing the update request: %w", err)
		}
	case UpdateHook:
		if err := s.callHook(ctx, m); err != nil {
			return UpdateInfo{}, err
		}
		b, _ := json.Marshal(UpdateResult{Version: rel.Version, From: s.version, State: UpdateStateRequested, Method: UpdateHook,
			Message: "The deploy hook took the request. The server restarts with the new version once it has downloaded it.", StartedAt: s.now().UTC()})
		if err := s.store.PutSettings(ctx, map[string]string{keyUpdateLast: string(b)}); err != nil {
			return UpdateInfo{}, storeError(err)
		}
		m[keyUpdateLast] = string(b)
	}
	s.record(ctx, a, "update.start", rel.Version, "from "+s.version+" "+map[string]string{UpdateContainer: "with the update container", UpdateHook: "with the deploy hook"}[method])
	return s.updateInfo(m), nil
}

// callHook calls the deploy hook: POST, the token as a bearer token, no
// redirects, a short time limit. Neither the token nor the answer's body
// end up in messages or logs.
func (s *Service) callHook(ctx context.Context, m map[string]string) error {
	raw := m[keyUpdateHookURL]
	if raw == "" {
		return coded(Invalid, "hook_address_first", "enter the address of the deploy hook first")
	}
	var token string
	if sealed := m[keyUpdateHookToken]; sealed != "" {
		b, err := base64.StdEncoding.DecodeString(sealed)
		if err == nil {
			b, err = s.secrets.Open(b, updateHookTokenPurpose)
		}
		if err != nil {
			return fmt.Errorf("opening the deploy hook token: %w", err)
		}
		token = string(b)
	}
	cctx, cancel := context.WithTimeout(ctx, hookTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodPost, raw, nil)
	if err != nil {
		return coded(Invalid, "hook_address_invalid", "the deploy hook's address is not valid")
	}
	req.Header.Set("User-Agent", "OwnMail")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := s.hookClient.Do(req)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return coded(Unavailable, "hook_timeout", "the deploy hook did not answer within {seconds} seconds", "seconds", strconv.Itoa(int(hookTimeout.Seconds())))
		}
		return coded(Unavailable, "hook_unreachable", "could not reach the deploy hook at {host}", "host", req.URL.Host)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		status := strconv.Itoa(resp.StatusCode)
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return coded(Unavailable, "hook_refused", "the deploy hook answered {status}; check the token", "status", status)
		}
		return coded(Unavailable, "hook_status", "the deploy hook answered {status}", "status", status)
	}
	return nil
}

func newHookClient() *http.Client {
	return &http.Client{
		Timeout: hookTimeout,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: hookTimeout,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
