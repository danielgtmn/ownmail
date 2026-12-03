package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
)

// Whole-state restore: a snapshot on a backup target back into a data
// directory (`ownmail restore`). Everything read from the target is
// untrusted: paths stay below their part, links must not lead out of it,
// and nothing is written below a link or over anything that exists.

// ErrInTheWay means data exists where a restore would write; see
// RestoreDataOptions.MoveAside.
var ErrInTheWay = errors.New("restore: data exists where the backup would go")

// ErrOtherServerSnapshot means the snapshot was made by a different program
// that uses the same backup format (OtherServerDBFile): it holds that
// program's database, which OwnMail cannot use.
var ErrOtherServerSnapshot = errors.New("restore: this backup was made by a different program and holds its database, not OwnMail's; " +
	"restore its mailboxes one by one in the administration instead (add the target there as backups from another server)")

// movedSuffix is put after the names of data that MoveAside moves.
const movedSuffix = ".before-restore-"

// dbJournals are the files SQLite keeps next to a database.
var dbJournals = []string{"-wal", "-shm", "-journal"}

// restoreParts are the parts of a snapshot a whole-state restore writes,
// in their order; each is a name directly in the data directory.
var restoreParts = []string{DBFile, SecretKeyFile, MailDir, TLSDir}

// Bounds of what a restore keeps in memory while it checks the links of
// a snapshot (the snapshot is not trusted). Variables for the tests.
var (
	restoreMaxKept     = 1 << 20
	restoreMaxBytes    = 256 << 20
	restoreMaxLinkWalk = 64 << 20
)

const (
	// restoreMaxDepth bounds the folders of one path.
	restoreMaxDepth = 4096
	// restoreMaxHops is how many links one link may lead through (Linux
	// follows 40 at most).
	restoreMaxHops = 40
)

// RestoreDataOptions are the choices of RestoreDataDir.
type RestoreDataOptions struct {
	// MoveAside renames what is in the way to
	// "<name>.before-restore-<UTC time>" instead of refusing.
	MoveAside bool
	// NoMail leaves the mail data out.
	NoMail bool
	// Progress, if set, is called after every file.
	Progress func(repo.RestoreProgress)
	// Now is the clock for the names of moved data; nil means time.Now.
	Now func() time.Time
}

// RestoreReport tells what RestoreDataDir did.
type RestoreReport struct {
	// Snapshot is the id of the restored snapshot ("latest" resolved).
	Snapshot string
	Parts    []string // parts that were restored
	Skipped  []string // parts of the snapshot that were not restored
	Moved    []string // paths moved aside (their new names)
	Removed  []string // stale database journals that were removed
	repo.RestoreSummary
}

// ResolveSnapshot returns id, or the id of the newest snapshot for
// "latest".
func ResolveSnapshot(ctx context.Context, r *repo.Repo, id string) (string, error) {
	if id != "latest" {
		return id, nil
	}
	snaps, err := r.Snapshots(ctx)
	if err != nil {
		return "", err
	}
	if len(snaps) == 0 {
		return "", errors.New("restore: the target holds no backups")
	}
	return snaps[0].ID, nil
}

// RestoreDataDir restores the snapshot snapshotID ("latest": the newest)
// into dataDir, which is created (0700) if it does not exist: ownmail.db,
// secret.key, the mail data and the certificates. It refuses a snapshot
// made by a different program (ErrOtherServerSnapshot) and one without a database. It
// first checks the whole snapshot (paths, links that would lead out of
// their part, database journals) and that nothing is in the way
// (ErrInTheWay, or moved aside with MoveAside), then removes journals of
// a former database and writes below an os.Root of dataDir, never over
// anything. The mail service gets its restored marker. OwnMail must not
// run on dataDir.
func RestoreDataDir(ctx context.Context, r *repo.Repo, snapshotID, dataDir string, o RestoreDataOptions) (RestoreReport, error) {
	var rep RestoreReport
	id, err := ResolveSnapshot(ctx, r, snapshotID)
	if err != nil {
		return rep, err
	}
	s, err := r.Snapshot(ctx, id)
	if err != nil {
		return rep, err
	}
	rep.Snapshot = s.ID
	parts, skipped, err := chooseParts(s.Parts, o.NoMail)
	if err != nil {
		return rep, err
	}
	rep.Skipped = skipped
	if err := checkSnapshot(ctx, s, parts); err != nil {
		return rep, err
	}

	// Check everything before changing anything.
	var inTheWay []string
	for _, p := range parts {
		full := filepath.Join(dataDir, p)
		if _, err := os.Lstat(full); err == nil {
			inTheWay = append(inTheWay, full)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return rep, err
		}
	}
	if len(inTheWay) > 0 && !o.MoveAside {
		return rep, fmt.Errorf("%w: %s (move it away first, or restore with -move-aside)", ErrInTheWay, strings.Join(inTheWay, ", "))
	}
	if fi, err := os.Lstat(dataDir); err == nil && !fi.IsDir() {
		return rep, fmt.Errorf("restore: %s is not a directory", dataDir)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return rep, err
	}

	now := time.Now
	if o.Now != nil {
		now = o.Now
	}
	stamp := now().UTC().Format("20060102T150405Z")
	// A database moves together with its journals; journals without their
	// database are stale and would be applied to the restored one.
	for _, db := range restoredDatabases(parts) {
		top, below, _ := strings.Cut(db, "/")
		if below != "" && slices.Contains(inTheWay, filepath.Join(dataDir, top)) {
			continue // moves with its folder
		}
		base := filepath.Join(dataDir, db)
		moving := slices.Contains(inTheWay, base)
		for _, j := range dbJournals {
			p := base + j
			if _, err := os.Lstat(p); err != nil {
				continue
			}
			if moving {
				to := base + movedSuffix + stamp + j
				if err := moveAside(p, to); err != nil {
					return rep, err
				}
				rep.Moved = append(rep.Moved, to)
				continue
			}
			if err := os.Remove(p); err != nil {
				return rep, err
			}
			rep.Removed = append(rep.Removed, p)
		}
	}
	for _, p := range inTheWay {
		to := p + movedSuffix + stamp
		if err := moveAside(p, to); err != nil {
			return rep, err
		}
		rep.Moved = append(rep.Moved, to)
	}

	root, err := os.OpenRoot(dataDir)
	if err != nil {
		return rep, err
	}
	defer root.Close()
	sum, err := r.RestoreFiles(ctx, s.ID, root, repo.RestoreOptions{Filter: repo.Under(parts...), Progress: o.Progress})
	rep.RestoreSummary = sum
	if err != nil {
		return rep, err
	}
	if slices.Contains(parts, MailDir) {
		// The backup has the marker; a snapshot without it still must not
		// make mail programs show messages that are not there any more.
		name := path.Join(MailDir, RestoredMarker)
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			err = f.Close()
		} else if errors.Is(err, fs.ErrExist) {
			err = nil
		}
		if err != nil {
			return rep, err
		}
	}
	rep.Parts = parts
	return rep, nil
}

// chooseParts returns the parts of a snapshot (its manifest's list) a
// restore writes, and those it leaves out.
func chooseParts(snapParts []string, noMail bool) (parts, skipped []string, err error) {
	if slices.Contains(snapParts, OtherServerDBFile) && !slices.Contains(snapParts, DBFile) {
		return nil, nil, ErrOtherServerSnapshot
	}
	if !slices.Contains(snapParts, DBFile) {
		return nil, nil, fmt.Errorf("restore: the backup holds no %s, so it cannot restore a server", DBFile)
	}
	for i, p := range snapParts {
		if slices.Contains(snapParts[:i], p) {
			return nil, nil, fmt.Errorf("restore: the backup names the part %q twice", p)
		}
	}
	for _, p := range restoreParts {
		if !slices.Contains(snapParts, p) {
			continue
		}
		if p == MailDir && noMail {
			skipped = append(skipped, p)
			continue
		}
		parts = append(parts, p)
	}
	for _, p := range snapParts {
		if !slices.Contains(restoreParts, p) {
			skipped = append(skipped, p)
		}
	}
	return parts, skipped, nil
}

// restoredDatabases are the SQLite databases (relative to the data
// directory) the parts bring back.
func restoredDatabases(parts []string) []string {
	dbs := []string{DBFile}
	if slices.Contains(parts, MailDir) {
		dbs = append(dbs, MailDir+"/"+mailDB)
	}
	return dbs
}

// checkSnapshot checks the entries of the parts that are restored: the
// files that are parts are files, the other parts are folders, no
// database journal comes along, and every link is relative and leads,
// through the other links, nowhere outside its part.
func checkSnapshot(ctx context.Context, s *repo.Snapshot, parts []string) error {
	under := repo.Under(parts...)
	t := &restoreTree{}
	for e, err := range s.Entries(ctx) {
		if err != nil {
			return err
		}
		if !under(e.Path) {
			continue
		}
		if err := checkRestoreEntry(e); err != nil {
			return err
		}
		if err := t.add(e); err != nil {
			return fmt.Errorf("restore: %w", err)
		}
	}
	if err := t.checkLinks(); err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	return nil
}

func checkRestoreEntry(e repo.Entry) error {
	p := e.Path
	if strings.Count(p, "/") >= restoreMaxDepth {
		return fmt.Errorf("restore: the backup holds a path too deep (%q…)", p[:min(len(p), 64)])
	}
	part, rest, _ := strings.Cut(p, "/")
	isDir, isLink := e.Mode.IsDir(), e.Mode&fs.ModeSymlink != 0
	switch {
	case part == DBFile || part == SecretKeyFile:
		if rest != "" || !e.Mode.IsRegular() {
			return fmt.Errorf("restore: %s in the backup is not a file", part)
		}
	case rest == "":
		if !isDir {
			return fmt.Errorf("restore: %s in the backup is not a folder", part)
		}
	}
	if part == MailDir {
		for _, j := range dbJournals {
			if strings.EqualFold(rest, mailDB+j) {
				return fmt.Errorf("restore: the backup holds the database journal %q", p)
			}
		}
	}
	if isLink && !linkInside(p, e.Link) {
		return fmt.Errorf("restore: the link %q in the backup points outside its part (%q)", p, e.Link)
	}
	return nil
}

// linkInside reports whether a link at p (a slash path in the snapshot)
// with target link is relative and stays inside the part p lies in, as
// text.
func linkInside(p, link string) bool {
	if link == "" || path.IsAbs(link) || strings.HasPrefix(link, "\\") || strings.ContainsRune(link, 0) {
		return false
	}
	part, _, _ := strings.Cut(p, "/")
	t := path.Join(path.Dir(p), link)
	return t == part || strings.HasPrefix(t, part+"/")
}

// restoreTree is what a restore knows of a snapshot: its folders and
// links (not the files). A snapshot names every folder before what lies
// in it, so what is in a folder is exactly what the snapshot names, and a
// link can be followed as the file system will, through the other links.
// The parts are the names directly in the root; a link must stay inside
// its part.
type restoreTree struct {
	root        restoreNode
	kept, bytes int
}

type restoreNode struct {
	parent *restoreNode
	depth  int
	kids   map[string]*restoreNode // folders and links
	link   string
	isLink bool
}

func (t *restoreTree) add(e repo.Entry) error {
	dir, base := path.Split(e.Path)
	parent := &t.root
	if dir != "" {
		for seg := range strings.SplitSeq(strings.TrimSuffix(dir, "/"), "/") {
			k := parent.kids[seg]
			if k == nil {
				return fmt.Errorf("%q comes without its folder before it", e.Path)
			}
			if k.isLink {
				return fmt.Errorf("%q lies below a link", e.Path)
			}
			parent = k
		}
	}
	if parent.kids[base] != nil {
		return fmt.Errorf("%q is in the backup twice", e.Path)
	}
	isLink := e.Mode&fs.ModeSymlink != 0
	if !e.Mode.IsDir() && !isLink {
		return nil
	}
	t.kept++
	t.bytes += len(e.Path) + len(e.Link)
	if t.kept > restoreMaxKept || t.bytes > restoreMaxBytes {
		return errors.New("too many folders and links")
	}
	if parent.kids == nil {
		parent.kids = map[string]*restoreNode{}
	}
	parent.kids[base] = &restoreNode{parent: parent, depth: parent.depth + 1, link: e.Link, isLink: isLink}
	return nil
}

// checkLinks follows every link component by component through the other
// links, and refuses one that leaves its part or leads through more than
// restoreMaxHops links.
func (t *restoreTree) checkLinks() error {
	budget := restoreMaxLinkWalk
	var walk func(n *restoreNode, name string) error
	walk = func(n *restoreNode, name string) error {
		if n.isLink {
			if err := t.follow(n, name, &budget); err != nil {
				return err
			}
		}
		for k, kid := range n.kids {
			if err := walk(kid, path.Join(name, k)); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(&t.root, "")
}

func (t *restoreTree) follow(link *restoreNode, name string, budget *int) error {
	const floor = 1 // the part: the folder directly in the data directory
	outside := fmt.Errorf("the link %q in the backup leads outside its part (%q)", name, link.link)
	var stack []string // what is left to follow, next on top
	push := func(target string) {
		segs := strings.Split(target, "/")
		for i := len(segs) - 1; i >= 0; i-- {
			stack = append(stack, segs[i])
		}
	}
	cur, hops := link.parent, 0
	push(link.link)
	for len(stack) > 0 {
		seg := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if *budget -= len(seg) + 1; *budget < 0 {
			return errors.New("the links in the backup are too many to follow")
		}
		if cur.depth < floor {
			return outside
		}
		switch seg {
		case "", ".":
			continue
		case "..":
			if cur.depth <= floor {
				return outside
			}
			cur = cur.parent
			continue
		}
		k := cur.kids[seg]
		switch {
		case k == nil:
			// A file of the backup, or nothing: the file system stops here,
			// unless it ignores case or Unicode normalization and finds a
			// folder or link of the backup under this name. Going down from
			// there stays inside (every link is checked from where it is),
			// but going up does not: so nothing may be left to follow up.
			if slices.Contains(stack, "..") {
				return outside
			}
			return nil
		case k.isLink:
			if hops++; hops > restoreMaxHops {
				return fmt.Errorf("the link %q in the backup leads through too many links", name)
			}
			if k.link == "" || path.IsAbs(k.link) {
				return outside
			}
			push(k.link)
		default:
			cur = k
		}
	}
	return nil
}

// moveAside renames from to to, refusing to replace anything.
func moveAside(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return fmt.Errorf("restore: %s exists already", to)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(from, to)
}
