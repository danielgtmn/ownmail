package control

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ownlabs-dev/depot"

	"github.com/ownlabs-dev/ownmail/internal/backup"
	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	"github.com/ownlabs-dev/ownmail/internal/backup/target"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// Scheduled backups to targets off the server (#9). Admins add targets (S3-compatible storage, SFTP, a folder on this
// server), set when backups run and which are kept, and can start one at
// once. OwnMail backs up in its own process: RunBackups
// starts due backups, one at a time, and talks to the targets through
// internal/backup/repo and internal/backup/target directly.
//
// The recovery key opens every backup of this server. It is made when the
// first target is set up and handed out (by AddBackupTarget, and by
// RecoveryKey) until an admin confirms it is kept safe
// (ConfirmRecoveryKey); otherwise it is kept only sealed in the database.
//
// A target can also hold backups of another server in the same format:
// added restore-only with that server's recovery key, it is never written
// to, only read to restore single mailboxes (mailrestore.go).

// Purposes of sealed values; part of the stored format, never change them.
const (
	backupCredentialsPurpose = "ownpanel/backup/target-credentials"
	backupKeyPurpose         = "ownpanel/backup/recovery-key"
)

const (
	// backupKeepRuns is how many runs of each target are kept.
	backupKeepRuns = 100
	// backupDefaultTime is when new targets are backed up.
	backupDefaultTime = "03:00"
	// backupDefaultAlertDays: a target is overdue after this many days
	// without a backup that worked.
	backupDefaultAlertDays = 3
	backupMaxAlertDays     = 365
	// backupTimeout bounds setting a target up and testing it.
	backupTimeout     = 2 * time.Minute
	backupListTimeout = 5 * time.Minute
	maxBackupName     = 100
	maxBackupSetting  = 4096
	maxBackupKey      = 64 << 10
	maxBackupHostKeys = 32
	maxBackupTargets  = 16
	// backupCacheDir is the cache of backups below the data directory.
	backupCacheDir = "backup-cache"
	// testObjectSize is the size of what a test writes to a target.
	testObjectSize = 64
)

// backups is the backup state of the service.
type backups struct {
	// dataDir is what is backed up ("" : backups cannot run here, tests);
	// cacheDir keeps the backup cache.
	dataDir, cacheDir string
	// mu serializes changes to targets and the recovery key.
	mu sync.Mutex
	// run is the backup under way and the ones asked for (backuprun.go).
	run backupRunner
	// lists, snapMailboxes and restores are for restoring mailboxes
	// (mailrestore.go).
	lists         mailboxBackupLists
	snapMailboxes snapshotMailboxes
	restores      mailRestores
}

func newBackups(dataDir, cacheDir string) *backups {
	if cacheDir == "" && dataDir != "" {
		cacheDir = filepath.Join(dataDir, backupCacheDir)
	}
	return &backups{dataDir: dataDir, cacheDir: cacheDir, run: backupRunner{wake: make(chan struct{}, 1)}}
}

// ---- types ----

// BackupTargetSettings are a target's settings (see internal/backup/target
// for each). The secret ones (secret_access_key, password, private_key,
// private_key_passphrase) are only ever written: they never come back, and
// left empty when changing a target, the stored ones stay.
type BackupTargetSettings struct {
	Type                 string   `json:"type"`
	Endpoint             string   `json:"endpoint,omitempty"`
	Region               string   `json:"region,omitempty"`
	Bucket               string   `json:"bucket,omitempty"`
	Prefix               string   `json:"prefix,omitempty"`
	PathStyle            bool     `json:"path_style,omitempty"`
	AccessKeyID          string   `json:"access_key_id,omitempty"`
	SecretAccessKey      string   `json:"secret_access_key,omitempty"`
	Addr                 string   `json:"addr,omitempty"`
	User                 string   `json:"user,omitempty"`
	Password             string   `json:"password,omitempty"`
	PrivateKey           string   `json:"private_key,omitempty"`
	PrivateKeyPassphrase string   `json:"private_key_passphrase,omitempty"`
	HostKeys             []string `json:"host_keys,omitempty"`
	Root                 string   `json:"root,omitempty"`
	// Dir is the folder on this server of a local target.
	Dir string `json:"dir,omitempty"`
}

// BackupSchedule is when a target is backed up: daily at Times (server
// time, "03:00"; none: only when asked), and after how many days without a
// backup that worked it counts as overdue (0: never).
type BackupSchedule struct {
	Times          []string `json:"times"`
	AlertAfterDays int      `json:"alert_after_days"`
}

// BackupRetention is which backups are kept after each backup: the newest
// Last, and the newest of each of the last Daily days, Weekly weeks and
// Monthly months.
type BackupRetention struct {
	Last    int `json:"last"`
	Daily   int `json:"daily"`
	Weekly  int `json:"weekly"`
	Monthly int `json:"monthly"`
}

// defaultRetention keeps 7 daily, 4 weekly and 6 monthly backups.
var defaultRetention = BackupRetention{Daily: 7, Weekly: 4, Monthly: 6}

// maxKeep bounds each number of a retention.
const maxKeep = 10000

func (r BackupRetention) validate() error {
	for _, n := range []int{r.Last, r.Daily, r.Weekly, r.Monthly} {
		if n < 0 || n > maxKeep {
			return coded(Invalid, "keep_range", "the numbers of backups to keep must be between 0 and {max}", "max", strconv.Itoa(maxKeep))
		}
	}
	if r.Last+r.Daily+r.Weekly+r.Monthly == 0 {
		return coded(Invalid, "keep_one_backup", "keep at least one backup")
	}
	return nil
}

func (r BackupRetention) policy() repo.Policy {
	return repo.Policy{Last: r.Last, Daily: r.Daily, Weekly: r.Weekly, Monthly: r.Monthly}
}

// BackupTargetInput adds a target. Schedule, Retention and Parts are
// optional (daily at 03:00, overdue after 3 days; 7 daily, 4 weekly, 6
// monthly; every part). With RestoreOnly the target holds backups of
// another server: RecoveryKey is that server's key, and nothing is ever
// written there (Schedule, Retention and Parts are ignored).
type BackupTargetInput struct {
	Name      string
	Settings  BackupTargetSettings
	Schedule  *BackupSchedule
	Retention *BackupRetention
	// Parts are what is backed up (backup.Part*); "server" is always
	// added.
	Parts       []string
	RestoreOnly bool
	RecoveryKey string
}

// BackupTargetChange changes a target's name, settings or parts; nil
// fields stay.
type BackupTargetChange struct {
	Name     *string
	Settings *BackupTargetSettings
	Parts    *[]string
}

// BackupProgress is how far a backup under way is: the part being backed
// up, the parts done before it, and the counts so far over all parts.
type BackupProgress struct {
	Part      string    `json:"part"`
	Done      []string  `json:"done"`
	Files     int64     `json:"files"`
	Bytes     int64     `json:"bytes"`
	NewBytes  int64     `json:"new_bytes"`
	Uploaded  int64     `json:"uploaded"`
	UpdatedAt time.Time `json:"updated_at"`
}

// BackupRunPart is the size of one part of a backup run.
type BackupRunPart = store.BackupRunPart

// BackupRun is one backup run to a target.
type BackupRun struct {
	ID         string    `json:"id"`
	Trigger    string    `json:"trigger"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	SnapshotID string    `json:"snapshot_id"`
	Files      int64     `json:"files"`
	Bytes      int64     `json:"bytes"`
	NewBytes   int64     `json:"new_bytes"`
	Uploaded   int64     `json:"uploaded"`
	Pruned     int       `json:"pruned"`
	Error      string    `json:"error"`
	// Skipped is how many files the backup left out (they could not be
	// read, or are special files such as sockets); the rest is saved.
	// SkippedFirst names the first few.
	Skipped      int64           `json:"skipped"`
	SkippedFirst []BackupSkipped `json:"skipped_first"`
	// Parts are the sizes of the parts it backed up (empty for a run that
	// failed); ExcludedSites is always 0 (kept so the answer keeps
	// its shape); ExcludedMailboxes how many mailboxes were left
	// out.
	Parts             []BackupRunPart `json:"parts"`
	ExcludedSites     int             `json:"excluded_sites"`
	ExcludedMailboxes int             `json:"excluded_mailboxes"`
}

// BackupSkipped is a file a backup left out, and why.
type BackupSkipped struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// BackupRunning is a run under way. Progress is nil until the backup
// first reports it; ExpectedFiles is how many files the last backup that
// worked held (nil if none did), to show how far it is.
type BackupRunning struct {
	Trigger       string          `json:"trigger"`
	StartedAt     time.Time       `json:"started_at"`
	Progress      *BackupProgress `json:"progress"`
	ExpectedFiles *int64          `json:"expected_files"`
}

// BackupTarget is what callers see of a target. Credentials never leave
// OwnMail: CredentialsSet only names which are stored.
type BackupTarget struct {
	ID             string               `json:"id"`
	Name           string               `json:"name"`
	Type           string               `json:"type"`
	Description    string               `json:"description"`
	Settings       BackupTargetSettings `json:"settings"`
	CredentialsSet []string             `json:"credentials_set"`
	RepositoryID   string               `json:"repository_id"`
	// RestoreOnly: the target holds backups of another server; it is only
	// read (to restore mailboxes), never backed up to.
	RestoreOnly bool            `json:"restore_only"`
	Schedule    BackupSchedule  `json:"schedule"`
	Retention   BackupRetention `json:"retention"`
	// Parts are what is backed up, in the order of backup.AllParts;
	// always with "server" (none for a restore-only target).
	Parts []string `json:"parts"`
	// NextRun is the next scheduled backup (nil without times).
	NextRun     *time.Time `json:"next_run"`
	LastRun     *BackupRun `json:"last_run"`
	LastSuccess *BackupRun `json:"last_success"`
	// Overdue: no backup worked for longer than AlertAfterDays.
	Overdue bool `json:"overdue"`
	// Running is the run under way; Requested: "back up now" waits for
	// another backup to end.
	Running   *BackupRunning `json:"running"`
	Requested bool           `json:"requested"`
	// RequestStuck is always false (kept so the answer keeps its
	// shape: OwnMail starts backups itself).
	RequestStuck bool       `json:"request_stuck"`
	CheckedAt    *time.Time `json:"checked_at"`
	CheckError   string     `json:"check_error"`
	CreatedBy    string     `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// BackupStatus is everything the backup page shows.
type BackupStatus struct {
	// Scheduled: schedules and "back up now" work here.
	Scheduled bool `json:"scheduled"`
	// CanConnect: targets can be added and tested here.
	CanConnect bool `json:"can_connect"`
	// RecoveryKeySet: a recovery key is in use (a target was set up with
	// it, or it was confirmed).
	RecoveryKeySet bool `json:"recovery_key_set"`
	// RecoveryKeyUnconfirmed: targets use the recovery key, but no admin
	// confirmed yet that it is kept safe; RecoveryKey still hands it out.
	RecoveryKeyUnconfirmed bool           `json:"recovery_key_unconfirmed"`
	Targets                []BackupTarget `json:"targets"`
}

// BackupTargetAdded is a new target. RecoveryKey is set while no admin
// confirmed the recovery key (ConfirmRecoveryKey): keep it somewhere other
// than the server, then confirm; after that it is never shown again.
type BackupTargetAdded struct {
	Target      BackupTarget `json:"target"`
	RecoveryKey string       `json:"recovery_key,omitempty"`
}

// BackupTestResult is the result of testing a target's connection. State
// is "empty" (nothing set up there), "ours" (set up, and this server's
// recovery key opens it) or "other" (set up with another recovery key).
type BackupTestResult struct {
	OK    bool   `json:"ok"`
	State string `json:"state,omitempty"`
	Error string `json:"error,omitempty"`
}

// BackupSnapshot is one backup on a target.
type BackupSnapshot struct {
	ID    string    `json:"id"`
	Time  time.Time `json:"time"`
	Host  string    `json:"host"`
	Parts []string  `json:"parts"`
	Files int64     `json:"files"`
	Bytes int64     `json:"bytes"`
	// Error: the backup's list of files could not be read.
	Error string `json:"error,omitempty"`
}

// ---- permissions and plumbing ----

// Who may do what with backups (#9):
//
//   - see targets, runs and backups: admins, also with a read-only access
//     token (needBackupsRead);
//   - start a backup now, test a stored target: admins, also with an
//     access token that may write (needBackups); a backup only goes where
//     an admin already sent them and removes nothing the keeping rule
//     would not;
//   - everything else, never with an access token (needBackupsPerson):
//     adding, changing or removing a target (its settings decide where
//     every mailbox's mail and the server's key go; its parts, schedule
//     and keeping decide what survives: backing up less plus keeping one
//     backup would let a token wipe every mail backup there), and testing
//     new settings;
//   - see the recovery key: only signed in with a password (needSession).
func (s *Service) needBackups(a Actor) error {
	if err := needAdmin(a); err != nil {
		return err
	}
	return s.backupsReady()
}

func (s *Service) needBackupsRead(a Actor) error {
	if err := needAdminRead(a); err != nil {
		return err
	}
	return s.backupsReady()
}

func (s *Service) needBackupsPerson(a Actor, what string) error {
	if err := needAdmin(a); err != nil {
		return err
	}
	if err := needPerson(a, what); err != nil {
		return err
	}
	return s.backupsReady()
}

func (s *Service) backupsReady() error {
	if s.secrets == nil {
		return errorf(Internal, "backups need the server's secret key")
	}
	return nil
}

// backupCredentials are the secret settings, sealed together.
type backupCredentials struct {
	SecretAccessKey      string `json:"secret_access_key,omitempty"`
	Password             string `json:"password,omitempty"`
	PrivateKey           string `json:"private_key,omitempty"`
	PrivateKeyPassphrase string `json:"private_key_passphrase,omitempty"`
}

// backupConfigOf builds and checks a target's settings; secrets left empty
// come from old (nil: none) when the type and the place they sign in to
// stay. A saved secret never goes to a new address, user or account: that
// would hand it to whoever runs the new place.
func (s *Service) backupConfigOf(in BackupTargetSettings, old *target.Config) (target.Config, error) {
	c := target.Config{
		Kind: target.Kind(strings.TrimSpace(in.Type)), Endpoint: strings.TrimSpace(in.Endpoint),
		Region: strings.TrimSpace(in.Region), Bucket: strings.TrimSpace(in.Bucket), Prefix: strings.TrimSpace(in.Prefix),
		PathStyle: in.PathStyle, AccessKeyID: strings.TrimSpace(in.AccessKeyID), SecretAccessKey: in.SecretAccessKey,
		Addr: strings.TrimSpace(in.Addr), User: strings.TrimSpace(in.User), Password: in.Password,
		PrivateKey: in.PrivateKey, PrivateKeyPassphrase: in.PrivateKeyPassphrase, Root: strings.TrimSpace(in.Root),
		Dir: strings.TrimSpace(in.Dir),
	}
	for _, k := range in.HostKeys {
		if k = strings.TrimSpace(k); k != "" {
			c.HostKeys = append(c.HostKeys, k)
		}
	}
	if old != nil && old.Kind == c.Kind {
		if c.SecretAccessKey == "" && old.SecretAccessKey != "" {
			if !sameS3Destination(c, *old) {
				return target.Config{}, coded(Invalid, "target_secret_again", "the storage or its access key changed: enter the secret key again")
			}
			c.SecretAccessKey = old.SecretAccessKey
		}
		if c.Password == "" && c.PrivateKey == "" && (old.Password != "" || old.PrivateKey != "") {
			if !sameSFTPDestination(c, *old) {
				return target.Config{}, coded(Invalid, "target_password_again", "the server, the lines that identify it, the user name or the folder changed: enter the password or key again")
			}
			c.Password, c.PrivateKey = old.Password, old.PrivateKey
			if c.PrivateKeyPassphrase == "" {
				c.PrivateKeyPassphrase = old.PrivateKeyPassphrase
			}
		}
	}
	switch c.Kind {
	case target.S3:
		c.Addr, c.User, c.Password, c.PrivateKey, c.PrivateKeyPassphrase, c.HostKeys, c.Root, c.Dir = "", "", "", "", "", nil, "", ""
	case target.SFTP:
		c.Endpoint, c.Region, c.Bucket, c.Prefix, c.PathStyle, c.AccessKeyID, c.SecretAccessKey, c.Dir = "", "", "", "", false, "", "", ""
	case target.Local:
		c = target.Config{Kind: target.Local, Dir: c.Dir}
	case "":
		return target.Config{}, coded(Invalid, "target_kind_needed", "choose where the backups go")
	default:
		return target.Config{}, coded(Invalid, "target_kind_unknown", "choose cloud storage, another server or a folder on this server for the backups")
	}
	for _, v := range []string{c.Endpoint, c.Region, c.Bucket, c.Prefix, c.AccessKeyID, c.SecretAccessKey, c.Addr,
		c.User, c.Password, c.PrivateKeyPassphrase, c.Root, c.Dir} {
		if len(v) > maxBackupSetting {
			return target.Config{}, coded(Invalid, "target_setting_too_long", "a setting is too long")
		}
	}
	if len(c.PrivateKey) > maxBackupKey {
		return target.Config{}, coded(Invalid, "target_key_too_long", "the private key is too long")
	}
	if len(c.HostKeys) > maxBackupHostKeys {
		return target.Config{}, coded(Invalid, "target_fingerprints_max", "at most {max} server fingerprints", "max", strconv.Itoa(maxBackupHostKeys))
	}
	for _, k := range c.HostKeys {
		if len(k) > maxBackupSetting {
			return target.Config{}, coded(Invalid, "target_fingerprint_too_long", "a server fingerprint is too long")
		}
	}
	if c.Kind == target.Local && c.Dir == "" {
		return target.Config{}, coded(Invalid, "target_folder_needed", "enter the folder")
	}
	if err := c.Validate(); err != nil {
		return target.Config{}, errorf(Invalid, "%s", backupSettingsProblem(err))
	}
	if c.Kind == target.Local {
		if err := s.checkLocalDir(c.Dir); err != nil {
			return target.Config{}, err
		}
	}
	return c, nil
}

// sameS3Destination: c signs in to the same storage as old, so old's
// secret key may stay.
func sameS3Destination(c, old target.Config) bool {
	return c.Endpoint == old.Endpoint && c.Region == old.Region && c.Bucket == old.Bucket && c.AccessKeyID == old.AccessKeyID
}

// sameSFTPDestination: c signs in to the same server, as the same user,
// as old, so old's password or key may stay.
func sameSFTPDestination(c, old target.Config) bool {
	return c.Addr == old.Addr && c.User == old.User && c.Root == old.Root && slices.Equal(c.HostKeys, old.HostKeys)
}

// checkLocalDir: the folder of a local target exists, is a folder, and is
// not inside the data directory (backups would back themselves up, and
// a restore of the data directory would bring them along).
func (s *Service) checkLocalDir(dir string) error {
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		return coded(Invalid, "target_folder_missing", "the folder does not exist on this server; create it first")
	}
	data := s.backups.dataDir
	if data == "" {
		return nil
	}
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	rel, err := filepath.Rel(real(data), real(dir))
	if err == nil && (rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))) {
		return coded(Invalid, "target_folder_in_data", "the folder must not be inside the server's data folder; choose a folder elsewhere, ideally on another disk")
	}
	return nil
}

// backupSettingsProblems words the problems target.Config.Validate finds
// for people, after the fields of the form; its own text names settings
// of the command line. TestBackupSettingsProblems makes every problem it
// can find appear here.
var backupSettingsProblems = map[string]string{
	"region is missing": "enter the region",
	"bucket is missing": "enter the bucket",
	"region may only hold lower-case letters, digits and '-' (such as fsn1 or eu-central-1)": "the region may only contain lower-case letters, digits and '-', such as fsn1 or eu-central-1",
	"access_key_id and secret_access_key are required":                                       "enter the access key and the secret key",
	"prefix is not a valid name (letters, digits, '-', '_', '.', '/')":                       "the folder in the bucket may only contain letters, digits, '-', '_', '.' and '/'",
	"endpoint must be a base URL such as https://fsn1.your-objectstorage.com":                "the storage address must be a web address such as https://fsn1.your-objectstorage.com, without a path",
	"endpoint must use https (http only on a loopback address, for testing)":                 "the storage address must start with https://",
	"endpoint must use https":                  "the storage address must start with https://",
	"addr is missing":                          "enter the server",
	"user is missing":                          "enter the user name",
	"password or private_key_file is required": "enter a password or a private key",
	"host_keys is required: the server's public key (see ssh-keyscan)": "enter the server fingerprint, so OwnMail knows it talks to the right server",
	"addr must be host or host:port":                                   "the server must be a host name or address, optionally with a port",
	"root is not a valid directory name":                               "the folder is not a valid folder name",
	"dir must be an absolute, clean directory name":                    "the folder must be a full path such as /srv/backups",
}

// backupSettingsProblem is what people are told about invalid settings.
func backupSettingsProblem(err error) string {
	if msg, ok := backupSettingsProblems[strings.TrimPrefix(err.Error(), "backup target: ")]; ok {
		return msg
	}
	slog.Warn("backup target settings refused", "err", err)
	return "the settings are not complete or not valid; check each field"
}

// splitBackupConfig returns the settings without secrets (JSON) and the
// sealed secrets.
func (s *Service) splitBackupConfig(c target.Config) (string, []byte, error) {
	pub := c
	pub.SecretAccessKey, pub.Password, pub.PrivateKey, pub.PrivateKeyPassphrase = "", "", "", ""
	pj, err := json.Marshal(pub)
	if err != nil {
		return "", nil, err
	}
	cj, err := json.Marshal(backupCredentials{SecretAccessKey: c.SecretAccessKey, Password: c.Password,
		PrivateKey: c.PrivateKey, PrivateKeyPassphrase: c.PrivateKeyPassphrase})
	if err != nil {
		return "", nil, err
	}
	defer clear(cj)
	return string(pj), s.secrets.Seal(cj, backupCredentialsPurpose), nil
}

// backupConfig puts a stored target's settings and secrets together.
func (s *Service) backupConfig(t store.BackupTarget) (target.Config, error) {
	var c target.Config
	dec := json.NewDecoder(strings.NewReader(t.Settings))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return target.Config{}, fmt.Errorf("backup target %s: stored settings: %w", t.ID, err)
	}
	plain, err := s.secrets.Open(t.Credentials, backupCredentialsPurpose)
	if err != nil {
		return target.Config{}, fmt.Errorf("backup target %s: the credentials do not open (the server's secret key changed?)", t.ID)
	}
	defer clear(plain)
	var cr backupCredentials
	if err := json.Unmarshal(plain, &cr); err != nil {
		return target.Config{}, fmt.Errorf("backup target %s: stored credentials: %w", t.ID, err)
	}
	c.SecretAccessKey, c.Password, c.PrivateKey, c.PrivateKeyPassphrase = cr.SecretAccessKey, cr.Password, cr.PrivateKey, cr.PrivateKeyPassphrase
	return c, nil
}

// backupRecoveryKey returns the server's recovery key and whether it was
// confirmed; with create, it makes and stores one if there is none.
func (s *Service) backupRecoveryKey(ctx context.Context, create bool) (repo.RecoveryKey, bool, error) {
	sealed, shown, err := s.store.BackupKey(ctx)
	if errors.Is(err, store.ErrNotFound) && create {
		k := repo.NewRecoveryKey()
		plain := []byte(k.Reveal())
		defer clear(plain)
		if err := s.store.PutBackupKey(ctx, s.secrets.Seal(plain, backupKeyPurpose)); err != nil {
			return repo.RecoveryKey{}, false, err
		}
		return k, false, nil
	}
	if err != nil {
		return repo.RecoveryKey{}, false, err
	}
	return openRecoveryKey(s, sealed, shown)
}

func openRecoveryKey(s *Service, sealed []byte, shown bool) (repo.RecoveryKey, bool, error) {
	plain, err := s.secrets.Open(sealed, backupKeyPurpose)
	if err != nil {
		return repo.RecoveryKey{}, false, errors.New("the recovery key does not open (the server's secret key changed?)")
	}
	defer clear(plain)
	k, err := repo.ParseRecoveryKey(string(plain))
	if err != nil {
		return repo.RecoveryKey{}, false, errors.New("the stored recovery key is damaged")
	}
	return k, shown, nil
}

// targetKey is the recovery key that opens a target: its own for a
// restore-only target, else the server's.
func (s *Service) targetKey(ctx context.Context, t store.BackupTarget) (repo.RecoveryKey, error) {
	if t.RestoreOnly {
		k, _, err := openRecoveryKey(s, t.RecoveryKey, true)
		return k, err
	}
	k, _, err := s.backupRecoveryKey(ctx, false)
	return k, err
}

// backupName checks a target's name.
func backupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", coded(Invalid, "target_name_needed", "give the target a name")
	case !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxBackupName:
		return "", coded(Invalid, "target_name_too_long", "the name is too long (at most {max} characters)", "max", strconv.Itoa(maxBackupName))
	case strings.IndexFunc(name, unicode.IsControl) >= 0:
		return "", coded(Invalid, "target_name_control", "the name must not contain control characters")
	}
	return name, nil
}

func backupSchedule(in BackupSchedule) (BackupSchedule, error) {
	times, err := parseTimes(strings.Join(in.Times, " "))
	if err != nil {
		return BackupSchedule{}, errorf(Invalid, "%s", err)
	}
	if in.AlertAfterDays < 0 || in.AlertAfterDays > backupMaxAlertDays {
		return BackupSchedule{}, coded(Invalid, "alert_days_range", "the days without a backup before a target counts as overdue must be between 0 (never) and {max}", "max", strconv.Itoa(backupMaxAlertDays))
	}
	return BackupSchedule{Times: times, AlertAfterDays: in.AlertAfterDays}, nil
}

// targetParts are the parts of a stored target: every part for one
// without a valid choice.
func targetParts(t store.BackupTarget) []string {
	p, err := backup.NormalizeParts(t.Parts)
	if err != nil {
		// Not written by OwnMail; back up everything rather than less.
		return slices.Clone(backup.AllParts)
	}
	return p
}

// backupParts checks a choice of parts.
func backupParts(in []string) ([]string, error) {
	p, err := backup.NormalizeParts(in)
	if err != nil {
		return nil, errorf(Invalid, "%s", err)
	}
	return p, nil
}

// backupHost names this server in snapshots and locks.
func (s *Service) backupHost() string {
	if h := s.MailHost(); h != "" {
		return h
	}
	h, _ := os.Hostname()
	return h
}

// newRunID returns a random id (32 hex digits).
func newRunID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// openTarget connects to a target.
func openTarget(ctx context.Context, c target.Config) (target.Store, error) {
	return c.Open(ctx)
}

// backupTest is what testing a target found.
type backupTest struct {
	// SetUp: the target holds backups (a config).
	SetUp bool
	// Opens: the key opens them; RepositoryID is then their id.
	Opens        bool
	RepositoryID string
}

// testTarget checks a target: with write, it writes, reads and deletes a
// small object; then it tells whether the target is set up and, with key,
// whether key opens it.
func testTarget(ctx context.Context, c target.Config, key *repo.RecoveryKey, write bool) (backupTest, error) {
	var res backupTest
	st, err := openTarget(ctx, c)
	if err != nil {
		return res, err
	}
	defer st.Close()
	if write {
		data := make([]byte, testObjectSize)
		if _, err := rand.Read(data); err != nil {
			return res, err
		}
		name := "ownmail-test-" + newRunID()[:16]
		if err := st.Put(ctx, name, bytes.NewReader(data), int64(len(data)), nil); err != nil {
			return res, fmt.Errorf("could not write to the target: %w", err)
		}
		got, gerr := readTestObject(ctx, st, name)
		derr := st.Delete(ctx, name)
		switch {
		case gerr != nil:
			return res, fmt.Errorf("could not read back from the target: %w", gerr)
		case !bytes.Equal(got, data):
			return res, errors.New("the target gave back something else than was written")
		case derr != nil:
			return res, fmt.Errorf("could not delete from the target: %w", derr)
		}
	}
	// "config" is the name of a target's settings in the backup format
	// (internal/backup/repo).
	if _, err := st.Stat(ctx, "config"); err == nil {
		res.SetUp = true
	} else if !errors.Is(err, depot.ErrNotFound) {
		return res, err
	}
	if res.SetUp && key != nil {
		r, err := repo.Open(ctx, st, *key, repo.Options{})
		switch {
		case err == nil:
			res.Opens, res.RepositoryID = true, r.ID()
		case !errors.Is(err, repo.ErrWrongKey):
			return res, err
		}
	}
	return res, nil
}

func readTestObject(ctx context.Context, st depot.Store, name string) ([]byte, error) {
	rc, err := st.Get(ctx, name)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, testObjectSize+1))
}

// openRepo connects to a target and opens the backups there with key. The
// caller closes the store.
func (s *Service) openRepo(ctx context.Context, c target.Config, key repo.RecoveryKey, cache bool) (*repo.Repo, target.Store, error) {
	st, err := openTarget(ctx, c)
	if err != nil {
		return nil, nil, err
	}
	opts := repo.Options{Host: s.backupHost()}
	if cache && s.backups.cacheDir != "" {
		if err := os.MkdirAll(s.backups.cacheDir, 0o700); err != nil {
			slog.Warn("no backup cache; every file is read in full", "err", err)
		} else {
			opts.CacheDir = s.backups.cacheDir
		}
	}
	r, err := repo.Open(ctx, st, key, opts)
	if err != nil {
		st.Close()
		return nil, nil, err
	}
	return r, st, nil
}

// ---- views ----

func backupRunView(r *store.BackupRun) *BackupRun {
	if r == nil {
		return nil
	}
	parts := slices.Clone(r.Parts)
	if parts == nil {
		parts = []BackupRunPart{}
	}
	return &BackupRun{ID: r.ID, Trigger: r.Trigger, Status: r.Status, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt,
		SnapshotID: r.SnapshotID, Files: r.Files, Bytes: r.Bytes, NewBytes: r.NewBytes, Uploaded: r.Uploaded,
		Pruned: r.Pruned, Error: r.Error, Skipped: r.Skipped, SkippedFirst: skippedView(r),
		Parts: parts, ExcludedMailboxes: r.ExcludedMailboxes}
}

func skippedView(r *store.BackupRun) []BackupSkipped {
	out := []BackupSkipped{}
	for i, p := range r.SkippedPaths {
		e := BackupSkipped{Path: p}
		if i < len(r.SkippedReasons) {
			e.Reason = r.SkippedReasons[i]
		}
		out = append(out, e)
	}
	return out
}

func (s *Service) backupTargetView(t store.BackupTarget, last, lastOK *store.BackupRun, now time.Time) BackupTarget {
	v := BackupTarget{ID: t.ID, Name: t.Name, Type: t.Kind, RepositoryID: t.RepositoryID, RestoreOnly: t.RestoreOnly,
		Schedule:  BackupSchedule{Times: strings.Fields(t.Schedule), AlertAfterDays: t.AlertDays},
		Retention: BackupRetention{Last: t.KeepLast, Daily: t.KeepDaily, Weekly: t.KeepWeekly, Monthly: t.KeepMonthly},
		Parts:     targetParts(t),
		LastRun:   backupRunView(last), LastSuccess: backupRunView(lastOK), CheckedAt: t.CheckedAt, CheckError: t.CheckError,
		CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, CredentialsSet: []string{}}
	if v.Schedule.Times == nil {
		v.Schedule.Times = []string{}
	}
	if t.RestoreOnly {
		v.Parts = []string{}
	}
	var c target.Config
	if json.Unmarshal([]byte(t.Settings), &c) == nil {
		v.Description = c.String()
		v.Settings = BackupTargetSettings{Type: string(c.Kind), Endpoint: c.Endpoint, Region: c.Region, Bucket: c.Bucket,
			Prefix: c.Prefix, PathStyle: c.PathStyle, AccessKeyID: c.AccessKeyID, Addr: c.Addr, User: c.User,
			HostKeys: c.HostKeys, Root: c.Root, Dir: c.Dir}
	}
	if full, err := s.backupConfig(t); err == nil {
		for _, f := range []struct {
			name string
			set  bool
		}{{"secret_access_key", full.SecretAccessKey != ""}, {"password", full.Password != ""},
			{"private_key", full.PrivateKey != ""}, {"private_key_passphrase", full.PrivateKeyPassphrase != ""}} {
			if f.set {
				v.CredentialsSet = append(v.CredentialsSet, f.name)
			}
		}
	}
	if !t.RestoreOnly && s.backups.dataDir != "" {
		if next := nextSlot(v.Schedule.Times, now); !next.IsZero() {
			v.NextRun = &next
		}
	}
	if r, requested := s.backups.run.state(t.ID); r != nil {
		v.Running = r
		if lastOK != nil {
			n := lastOK.Files
			v.Running.ExpectedFiles = &n
		}
	} else {
		v.Requested = requested
	}
	v.Overdue = !t.RestoreOnly && backupOverdue(t, lastOK, now)
	return v
}

// backupOverdue: no backup worked for longer than the target's alert days.
func backupOverdue(t store.BackupTarget, lastOK *store.BackupRun, now time.Time) bool {
	if t.AlertDays <= 0 {
		return false
	}
	since := t.CreatedAt
	if lastOK != nil {
		since = lastOK.FinishedAt
	}
	return now.Sub(since) > time.Duration(t.AlertDays)*24*time.Hour
}

func (s *Service) backupTargetByID(ctx context.Context, id string) (store.BackupTarget, error) {
	t, err := s.store.BackupTarget(ctx, id)
	if err != nil {
		return store.BackupTarget{}, storeError(err)
	}
	return t, nil
}

func (s *Service) oneBackupTargetView(ctx context.Context, t store.BackupTarget) (BackupTarget, error) {
	last, lastOK, err := s.store.LastBackupRuns(ctx, []string{t.ID})
	if err != nil {
		return BackupTarget{}, storeError(err)
	}
	return s.backupTargetView(t, last[t.ID], lastOK[t.ID], s.now()), nil
}

// ---- operations ----

// BackupStatus returns the targets with their schedule, retention, last
// runs and what runs now.
func (s *Service) BackupStatus(ctx context.Context, a Actor) (BackupStatus, error) {
	if err := s.needBackupsRead(a); err != nil {
		return BackupStatus{}, err
	}
	list, err := s.store.BackupTargets(ctx)
	if err != nil {
		return BackupStatus{}, storeError(err)
	}
	ids := make([]string, 0, len(list))
	own := false
	for _, t := range list {
		ids = append(ids, t.ID)
		own = own || !t.RestoreOnly
	}
	last, lastOK, err := s.store.LastBackupRuns(ctx, ids)
	if err != nil {
		return BackupStatus{}, storeError(err)
	}
	_, confirmed, kerr := s.store.BackupKey(ctx)
	if kerr != nil && !errors.Is(kerr, store.ErrNotFound) {
		return BackupStatus{}, storeError(kerr)
	}
	now := s.now()
	inUse := kerr == nil && (confirmed || own)
	out := BackupStatus{Scheduled: s.backups.dataDir != "", CanConnect: true,
		RecoveryKeySet: inUse, RecoveryKeyUnconfirmed: inUse && !confirmed, Targets: []BackupTarget{}}
	for _, t := range list {
		out.Targets = append(out.Targets, s.backupTargetView(t, last[t.ID], lastOK[t.ID], now))
	}
	return out, nil
}

// BackupTarget returns one target.
func (s *Service) BackupTarget(ctx context.Context, a Actor, id string) (BackupTarget, error) {
	if err := s.needBackupsRead(a); err != nil {
		return BackupTarget{}, err
	}
	t, err := s.backupTargetByID(ctx, id)
	if err != nil {
		return BackupTarget{}, err
	}
	return s.oneBackupTargetView(ctx, t)
}

// TestBackupSettings checks settings before a target is added: it writes,
// reads and deletes a small object there and tells whether backups are
// there already. A failed connection is a result, not an error.
func (s *Service) TestBackupSettings(ctx context.Context, a Actor, in BackupTargetSettings) (BackupTestResult, error) {
	if err := s.needBackupsPerson(a, "testing new backup settings"); err != nil {
		return BackupTestResult{}, err
	}
	c, err := s.backupConfigOf(in, nil)
	if err != nil {
		return BackupTestResult{}, err
	}
	var key *repo.RecoveryKey
	if k, _, err := s.backupRecoveryKey(ctx, false); err == nil {
		key = &k
	} else if !errors.Is(err, store.ErrNotFound) {
		return BackupTestResult{}, newError(Internal, err)
	}
	return s.testBackup(ctx, c, key, true), nil
}

func (s *Service) testBackup(ctx context.Context, c target.Config, key *repo.RecoveryKey, write bool) BackupTestResult {
	ctx, cancel := context.WithTimeout(ctx, backupTimeout)
	defer cancel()
	res, err := testTarget(ctx, c, key, write)
	if err != nil {
		return BackupTestResult{Error: backupFailure(err, c, revealed(key)...).Msg}
	}
	out := BackupTestResult{OK: true, State: "empty"}
	if res.SetUp {
		out.State = "other"
		if res.Opens {
			out.State = "ours"
		}
	}
	return out
}

// revealed is the written form of key for scrubbing ("" without one).
func revealed(key *repo.RecoveryKey) []string {
	if key == nil {
		return nil
	}
	return []string{key.Reveal()}
}

// TestBackupTarget tests a stored target's connection and remembers the
// result. A target that no longer holds its backups fails the test. A
// restore-only target is only read.
func (s *Service) TestBackupTarget(ctx context.Context, a Actor, id string) (BackupTestResult, error) {
	if err := s.needBackups(a); err != nil {
		return BackupTestResult{}, err
	}
	t, err := s.backupTargetByID(ctx, id)
	if err != nil {
		return BackupTestResult{}, err
	}
	c, err := s.backupConfig(t)
	if err != nil {
		return BackupTestResult{}, newError(Internal, err)
	}
	k, err := s.targetKey(ctx, t)
	if err != nil {
		return BackupTestResult{}, newError(Internal, err)
	}
	res := s.testBackup(ctx, c, &k, !t.RestoreOnly)
	if res.OK && res.State != "ours" {
		res = BackupTestResult{State: res.State, Error: "the connection works, but this target's backups are not there"}
	}
	now := s.now()
	if _, err := s.store.UpdateBackupTarget(ctx, id, func(t *store.BackupTarget) error {
		t.CheckedAt, t.CheckError = &now, res.Error
		return nil
	}); err != nil {
		return BackupTestResult{}, storeError(err)
	}
	return res, nil
}

// AddBackupTarget sets an empty target up and adds it. The first target
// makes the recovery key, which comes back in the result until an admin
// confirms it is kept safe (ConfirmRecoveryKey). Once the target is added,
// it answers no error, so the key is never lost in a failed answer. A
// target that holds backups made with this server's recovery key (one that
// was removed and is added again) is taken as it is. A restore-only target
// must hold backups that its own recovery key (in.RecoveryKey) opens.
func (s *Service) AddBackupTarget(ctx context.Context, a Actor, in BackupTargetInput) (BackupTargetAdded, error) {
	if err := s.needBackupsPerson(a, "adding a place for backups"); err != nil {
		return BackupTargetAdded{}, err
	}
	name, err := backupName(in.Name)
	if err != nil {
		return BackupTargetAdded{}, err
	}
	c, err := s.backupConfigOf(in.Settings, nil)
	if err != nil {
		return BackupTargetAdded{}, err
	}
	if in.RestoreOnly {
		return s.addRestoreOnlyTarget(ctx, a, name, c, in.RecoveryKey)
	}
	if in.RecoveryKey != "" {
		return BackupTargetAdded{}, coded(Invalid, "recovery_key_not_needed", "a recovery key is only given for a target with backups from another server")
	}
	sched := BackupSchedule{Times: []string{backupDefaultTime}, AlertAfterDays: backupDefaultAlertDays}
	if in.Schedule != nil {
		if sched, err = backupSchedule(*in.Schedule); err != nil {
			return BackupTargetAdded{}, err
		}
	}
	ret := defaultRetention
	if in.Retention != nil {
		if err := in.Retention.validate(); err != nil {
			return BackupTargetAdded{}, err
		}
		ret = *in.Retention
	}
	parts, err := backupParts(in.Parts)
	if err != nil {
		return BackupTargetAdded{}, err
	}

	b := s.backups
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := s.targetRoom(ctx); err != nil {
		return BackupTargetAdded{}, err
	}
	k, shown, err := s.backupRecoveryKey(ctx, true)
	if err != nil {
		return BackupTargetAdded{}, newError(Internal, err)
	}
	key := k.Reveal()
	ictx, cancel := context.WithTimeout(ctx, backupTimeout)
	defer cancel()
	repoID, adopted, err := s.initTarget(ictx, c, k)
	if err != nil {
		return BackupTargetAdded{}, err
	}
	pub, sealed, err := s.splitBackupConfig(c)
	if err != nil {
		return BackupTargetAdded{}, newError(Internal, err)
	}
	now := s.now()
	t, err := s.store.AddBackupTarget(ctx, store.BackupTarget{Name: name, Kind: string(c.Kind), Settings: pub, Credentials: sealed,
		RepositoryID: repoID, Schedule: strings.Join(sched.Times, " "), KeepLast: ret.Last, KeepDaily: ret.Daily,
		KeepWeekly: ret.Weekly, KeepMonthly: ret.Monthly, AlertDays: sched.AlertAfterDays, CheckedAt: &now, DueFrom: &now,
		Parts: parts}, a.UserID)
	if err != nil {
		return BackupTargetAdded{}, storeError(err)
	}
	out := BackupTargetAdded{}
	// Only a password sign-in gets the key here, like from RecoveryKey.
	if !shown && a.Via == ViaSession {
		out.RecoveryKey = key
	}
	detail := c.String() + "; backs up " + strings.Join(parts, ", ")
	if adopted {
		detail += ", with the backups already there"
	}
	if out.RecoveryKey != "" {
		detail += "; the recovery key was handed out and waits to be confirmed as kept safe"
	}
	s.record(ctx, a, "backup.target_add", name, detail)
	out.Target = s.addedTargetView(ctx, t)
	return out, nil
}

// targetRoom refuses one more target than maxBackupTargets.
func (s *Service) targetRoom(ctx context.Context) error {
	n, err := s.store.BackupTargets(ctx)
	if err != nil {
		return storeError(err)
	}
	if len(n) >= maxBackupTargets {
		return coded(Conflict, "targets_max", "at most {max} backup targets", "max", strconv.Itoa(maxBackupTargets))
	}
	return nil
}

// addedTargetView is the view of a target just added; without its runs if
// they cannot be read (the answer may carry the recovery key).
func (s *Service) addedTargetView(ctx context.Context, t store.BackupTarget) BackupTarget {
	v, err := s.oneBackupTargetView(ctx, t)
	if err != nil {
		slog.Warn("could not read the new backup target's runs", "target", t.ID, "err", err)
		return s.backupTargetView(t, nil, nil, s.now())
	}
	return v
}

// initTarget sets the target up with key, or takes it as it is when it
// holds backups key opens.
func (s *Service) initTarget(ctx context.Context, c target.Config, k repo.RecoveryKey) (repoID string, adopted bool, _ error) {
	st, err := openTarget(ctx, c)
	if err != nil {
		return "", false, backupFailure(err, c, k.Reveal())
	}
	defer st.Close()
	opts := repo.Options{Host: s.backupHost()}
	r, err := repo.Init(ctx, st, k, opts)
	if errors.Is(err, repo.ErrExists) {
		adopted = true
		r, err = repo.Open(ctx, st, k, opts)
		if errors.Is(err, repo.ErrWrongKey) {
			return "", false, coded(Conflict, "target_other_key", "this place holds backups made with another recovery key; choose an empty place (another bucket or folder), or add it as a place with backups from another server to restore mailboxes from it")
		}
	}
	if err != nil {
		return "", false, backupFailure(err, c, k.Reveal())
	}
	return r.ID(), adopted, nil
}

// addRestoreOnlyTarget adds a target with backups of another server,
// opened with that server's recovery key. Nothing is written there.
func (s *Service) addRestoreOnlyTarget(ctx context.Context, a Actor, name string, c target.Config, keyText string) (BackupTargetAdded, error) {
	if strings.TrimSpace(keyText) == "" {
		return BackupTargetAdded{}, coded(Invalid, "recovery_key_needed", "enter the recovery key of the backups there")
	}
	k, err := repo.ParseRecoveryKey(keyText)
	if err != nil {
		return BackupTargetAdded{}, coded(Invalid, "recovery_key_invalid", "this is not a valid recovery key (check for typos)")
	}
	b := s.backups
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := s.targetRoom(ctx); err != nil {
		return BackupTargetAdded{}, err
	}
	octx, cancel := context.WithTimeout(ctx, backupTimeout)
	defer cancel()
	r, st, err := s.openRepo(octx, c, k, false)
	switch {
	case errors.Is(err, repo.ErrNoRepository):
		return BackupTargetAdded{}, coded(Invalid, "target_no_backups", "there are no backups there to restore from")
	case errors.Is(err, repo.ErrWrongKey):
		return BackupTargetAdded{}, coded(Invalid, "recovery_key_wrong", "the recovery key does not open the backups there")
	case err != nil:
		return BackupTargetAdded{}, backupFailure(err, c, k.Reveal())
	}
	st.Close()
	pub, sealed, err := s.splitBackupConfig(c)
	if err != nil {
		return BackupTargetAdded{}, newError(Internal, err)
	}
	plain := []byte(k.Reveal())
	sealedKey := s.secrets.Seal(plain, backupKeyPurpose)
	clear(plain)
	now := s.now()
	t, err := s.store.AddBackupTarget(ctx, store.BackupTarget{Name: name, Kind: string(c.Kind), Settings: pub, Credentials: sealed,
		RepositoryID: r.ID(), RestoreOnly: true, RecoveryKey: sealedKey, CheckedAt: &now, DueFrom: &now, Parts: []string{}}, a.UserID)
	if err != nil {
		return BackupTargetAdded{}, storeError(err)
	}
	s.record(ctx, a, "backup.target_add", name, c.String()+"; backups from another server, only read to restore mailboxes")
	return BackupTargetAdded{Target: s.addedTargetView(ctx, t)}, nil
}

// RecoveryKey hands out the recovery key while no admin confirmed that it
// is kept safe; after that it is not found. Only a password sign-in gets
// it, and every time it is handed out the activity log says so (never the
// key).
func (s *Service) RecoveryKey(ctx context.Context, a Actor) (string, error) {
	if err := s.needRecoveryKey(a); err != nil {
		return "", err
	}
	if err := needSession(a, "showing the recovery key"); err != nil {
		return "", err
	}
	k, confirmed, err := s.backupRecoveryKey(ctx, false)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return "", coded(NotFound, "recovery_key_none", "no recovery key was made yet")
	case err != nil:
		return "", newError(Internal, err)
	case confirmed:
		return "", coded(NotFound, "recovery_key_hidden", "the recovery key was confirmed as kept safe and is not shown again")
	}
	s.record(ctx, a, "backup.recovery_key_shown", "recovery key", "shown; nobody confirmed yet that it is kept safe")
	return k.Reveal(), nil
}

// ConfirmRecoveryKey records that an admin keeps the recovery key safe;
// from then on it is never handed out again. Confirming again changes
// nothing.
func (s *Service) ConfirmRecoveryKey(ctx context.Context, a Actor) error {
	if err := s.needRecoveryKey(a); err != nil {
		return err
	}
	if err := needSession(a, "confirming the recovery key"); err != nil {
		return err
	}
	b := s.backups
	b.mu.Lock()
	defer b.mu.Unlock()
	_, confirmed, err := s.store.BackupKey(ctx)
	if err != nil {
		return storeError(err)
	}
	if confirmed {
		return nil
	}
	if err := s.store.MarkBackupKeyShown(ctx); err != nil {
		return storeError(err)
	}
	s.record(ctx, a, "backup.recovery_key_confirmed", "recovery key", "confirmed as kept safe; it is not shown again")
	return nil
}

// needRecoveryKey: the recovery key is for admins only; anyone else is
// told there is none.
func (s *Service) needRecoveryKey(a Actor) error {
	err := s.needBackupsRead(a)
	var e *Error
	if errors.As(err, &e) && e.Kind == Forbidden {
		return coded(NotFound, "recovery_key_none_to_show", "no recovery key to show")
	}
	return err
}

// UpdateBackupTarget renames a target or changes its settings (new
// credentials, another address) or parts. New settings must still lead to
// this target's backups.
func (s *Service) UpdateBackupTarget(ctx context.Context, a Actor, id string, ch BackupTargetChange) (BackupTarget, error) {
	if err := s.needBackupsPerson(a, "changing a place for backups"); err != nil {
		return BackupTarget{}, err
	}
	b := s.backups
	b.mu.Lock()
	defer b.mu.Unlock()
	t, err := s.backupTargetByID(ctx, id)
	if err != nil {
		return BackupTarget{}, err
	}
	name := t.Name
	if ch.Name != nil {
		if name, err = backupName(*ch.Name); err != nil {
			return BackupTarget{}, err
		}
	}
	oldParts, parts := targetParts(t), targetParts(t)
	if ch.Parts != nil && !t.RestoreOnly {
		if parts, err = backupParts(*ch.Parts); err != nil {
			return BackupTarget{}, err
		}
	}
	var newCfg *target.Config
	if ch.Settings != nil {
		old, err := s.backupConfig(t)
		if err != nil {
			return BackupTarget{}, newError(Internal, err)
		}
		c, err := s.backupConfigOf(*ch.Settings, &old)
		if err != nil {
			return BackupTarget{}, err
		}
		k, err := s.targetKey(ctx, t)
		if err != nil {
			return BackupTarget{}, newError(Internal, err)
		}
		tctx, cancel := context.WithTimeout(ctx, backupTimeout)
		res, err := testTarget(tctx, c, &k, !t.RestoreOnly)
		cancel()
		if err != nil {
			return BackupTarget{}, backupFailure(err, c, k.Reveal())
		}
		if !res.Opens || res.RepositoryID != t.RepositoryID {
			return BackupTarget{}, coded(Conflict, "target_settings_other", "the connection works, but these settings do not lead to this target's backups")
		}
		newCfg = &c
	}
	var pub string
	var sealed []byte
	if newCfg != nil {
		if pub, sealed, err = s.splitBackupConfig(*newCfg); err != nil {
			return BackupTarget{}, newError(Internal, err)
		}
	}
	now := s.now()
	t, err = s.store.UpdateBackupTarget(ctx, id, func(row *store.BackupTarget) error {
		row.Name = name
		if !row.RestoreOnly {
			row.Parts = parts
		}
		if newCfg != nil {
			row.Kind, row.Settings, row.Credentials = string(newCfg.Kind), pub, sealed
			row.CheckedAt, row.CheckError = &now, ""
		}
		return nil
	})
	if err != nil {
		return BackupTarget{}, storeError(err)
	}
	var changes []string
	if ch.Name != nil {
		changes = append(changes, "name "+name)
	}
	if newCfg != nil {
		changes = append(changes, "settings: "+newCfg.String())
	}
	if !t.RestoreOnly && !slices.Equal(oldParts, parts) {
		changes = append(changes, "backs up "+strings.Join(parts, ", "))
	}
	if len(changes) > 0 {
		s.record(ctx, a, "backup.target_update", name, strings.Join(changes, "; "))
	}
	return s.oneBackupTargetView(ctx, t)
}

// SetBackupSchedule sets when a target is backed up and after how many
// days without a backup it counts as overdue. Times that passed already
// today wait for tomorrow.
func (s *Service) SetBackupSchedule(ctx context.Context, a Actor, id string, in BackupSchedule) (BackupTarget, error) {
	if err := s.needBackupsPerson(a, "changing when backups run"); err != nil {
		return BackupTarget{}, err
	}
	sched, err := backupSchedule(in)
	if err != nil {
		return BackupTarget{}, err
	}
	b := s.backups
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := s.notRestoreOnly(ctx, id); err != nil {
		return BackupTarget{}, err
	}
	now := s.now()
	t, err := s.store.UpdateBackupTarget(ctx, id, func(t *store.BackupTarget) error {
		if t.Schedule != strings.Join(sched.Times, " ") {
			t.DueFrom = &now
		}
		t.Schedule, t.AlertDays = strings.Join(sched.Times, " "), sched.AlertAfterDays
		return nil
	})
	if err != nil {
		return BackupTarget{}, storeError(err)
	}
	detail := "only when asked"
	if len(sched.Times) > 0 {
		detail = "daily at " + strings.Join(sched.Times, ", ")
	}
	if sched.AlertAfterDays > 0 {
		detail += fmt.Sprintf("; overdue after %d days without a backup", sched.AlertAfterDays)
	}
	s.record(ctx, a, "backup.schedule", t.Name, detail)
	return s.oneBackupTargetView(ctx, t)
}

// notRestoreOnly refuses changes that only make sense for targets that are
// backed up to.
func (s *Service) notRestoreOnly(ctx context.Context, id string) error {
	t, err := s.backupTargetByID(ctx, id)
	if err != nil {
		return err
	}
	if t.RestoreOnly {
		return coded(Conflict, "target_other_server", "this target holds backups of another server; OwnMail only restores from it")
	}
	return nil
}

// SetBackupRetention sets which backups of a target are kept.
func (s *Service) SetBackupRetention(ctx context.Context, a Actor, id string, r BackupRetention) (BackupTarget, error) {
	if err := s.needBackupsPerson(a, "changing how long backups are kept"); err != nil {
		return BackupTarget{}, err
	}
	if err := r.validate(); err != nil {
		return BackupTarget{}, err
	}
	b := s.backups
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := s.notRestoreOnly(ctx, id); err != nil {
		return BackupTarget{}, err
	}
	t, err := s.store.UpdateBackupTarget(ctx, id, func(t *store.BackupTarget) error {
		t.KeepLast, t.KeepDaily, t.KeepWeekly, t.KeepMonthly = r.Last, r.Daily, r.Weekly, r.Monthly
		return nil
	})
	if err != nil {
		return BackupTarget{}, storeError(err)
	}
	s.record(ctx, a, "backup.retention", t.Name, fmt.Sprintf("keep the newest %d, %d daily, %d weekly, %d monthly", r.Last, r.Daily, r.Weekly, r.Monthly))
	return s.oneBackupTargetView(ctx, t)
}

// RemoveBackupTarget removes a target. The backups on it stay there; a
// backup to it under way is stopped.
func (s *Service) RemoveBackupTarget(ctx context.Context, a Actor, id string) error {
	if err := s.needBackupsPerson(a, "removing a place for backups"); err != nil {
		return err
	}
	b := s.backups
	b.mu.Lock()
	defer b.mu.Unlock()
	t, err := s.backupTargetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteBackupTarget(ctx, id); err != nil {
		return storeError(err)
	}
	b.run.forget(id)
	s.record(ctx, a, "backup.target_remove", t.Name, "the backups on it were kept")
	return nil
}

// BackupSnapshots lists the backups on a target, newest first.
func (s *Service) BackupSnapshots(ctx context.Context, a Actor, id string) ([]BackupSnapshot, error) {
	if err := s.needBackupsRead(a); err != nil {
		return nil, err
	}
	t, err := s.backupTargetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	c, err := s.backupConfig(t)
	if err != nil {
		return nil, newError(Internal, err)
	}
	k, err := s.targetKey(ctx, t)
	if err != nil {
		return nil, newError(Internal, err)
	}
	lctx, cancel := context.WithTimeout(ctx, backupListTimeout)
	defer cancel()
	list, err := s.listSnapshots(lctx, c, k)
	if err != nil {
		return nil, backupFailure(err, c, k.Reveal())
	}
	return list, nil
}

// listSnapshots reads the backups on a target, newest first. A backup
// whose list of files cannot be read is listed with an error for people.
func (s *Service) listSnapshots(ctx context.Context, c target.Config, k repo.RecoveryKey) ([]BackupSnapshot, error) {
	r, st, err := s.openRepo(ctx, c, k, false)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	infos, err := r.Snapshots(ctx)
	if err != nil {
		return nil, err
	}
	out := []BackupSnapshot{}
	for _, info := range infos {
		row := BackupSnapshot{ID: info.ID, Time: info.Time, Parts: []string{}}
		sn, err := r.Snapshot(ctx, info.ID)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			code := backupCode(err)
			logTargetError("a backup on a target cannot be read", code, err.Error(), c, k.Reveal())
			_, row.Error = targetProblem(code)
			if code == "" {
				row.Error = "this backup cannot be read; the server log has the details"
			}
		} else {
			row.Host, row.Files, row.Bytes = sn.Host, sn.Files, sn.Bytes
			row.Parts = append(row.Parts, sn.Parts...)
		}
		out = append(out, row)
	}
	slices.SortStableFunc(out, func(x, y BackupSnapshot) int { return y.Time.Compare(x.Time) })
	return out, nil
}

// BackupRuns returns the runs of a target, newest first (at most limit,
// 1 to 100; 0 means 20).
func (s *Service) BackupRuns(ctx context.Context, a Actor, id string, limit int) ([]BackupRun, error) {
	if err := s.needBackupsRead(a); err != nil {
		return nil, err
	}
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > backupKeepRuns {
		return nil, errorf(Invalid, "limit must be between 1 and %d", backupKeepRuns)
	}
	if _, err := s.backupTargetByID(ctx, id); err != nil {
		return nil, err
	}
	runs, err := s.store.BackupRuns(ctx, id, limit)
	if err != nil {
		return nil, storeError(err)
	}
	out := make([]BackupRun, 0, len(runs))
	for i := range runs {
		out = append(out, *backupRunView(&runs[i]))
	}
	return out, nil
}
