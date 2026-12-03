package backup

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	mailconfig "github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
	"github.com/ownlabs-dev/ownmail/internal/mail/transfer"
)

// Restoring one mailbox from a snapshot (#9, as ownpanel's #164):
// RestoreMailbox fetches the mail of one mailbox and writes it as a zip in
// the form of the mail service's own export, every folder below one new
// folder ("Restored 2026-11-28/INBOX", …), with the flags and received
// dates from the snapshot's mail index. The caller hands that zip to the
// mail service's import; nothing here touches the mail service's data.
//
// What comes from the target is untrusted: only plain files directly in
// mail/messages/<storage id>/ with the name form of a message file are
// taken, each at most maxRestoreMessage bytes; the index is read read-only
// for the one mailbox (storage.ReadBackupIndex), its folder names and flags
// checked like a client's; the zip may not grow past what an import takes;
// and the work stops before the disk gets full.

const (
	// maxRestoreMessage: larger messages are left out (the mail service's
	// own limit is lower).
	maxRestoreMessage = 256 << 20
	// restoreMinFree is the free space the work leaves on the disk.
	restoreMinFree = 1 << 30
	// restoreSpaceEvery: how often (bytes written) free space is checked.
	restoreSpaceEvery = 64 << 20
	// maxRestoreDepth: folders below the new folder keep at most this many
	// levels (the import takes 20 in all); deeper levels are joined.
	maxRestoreDepth = 19
	// maxRestoreName is the longest folder name (bytes) the mail service
	// takes; maxRestoreTop leaves room below the new folder.
	maxRestoreName = 255
	maxRestoreTop  = 200
	// maxOpenSpools: spools kept open at once; the others are closed and
	// opened again when a message comes for them.
	maxOpenSpools = 16
	spoolBuffer   = 32 << 10
	// restoreArchiveName is the zip's name in its work folder.
	restoreArchiveName = "restore.zip"
	// maxMailConfig is the most of a snapshot's mail/config.json that is
	// read to find a mailbox by its address.
	maxMailConfig = 32 << 20
)

// Errors of RestoreMailbox the caller tells people about.
var (
	// ErrNoMailboxData: the snapshot holds no mail of the mailbox.
	ErrNoMailboxData = errors.New("this backup holds no mail of this mailbox")
	// ErrMailboxTooLarge: the mailbox's mail is more than one import takes.
	ErrMailboxTooLarge = fmt.Errorf("the mail of this mailbox is larger than an import takes (%d GB)", mailconfig.MaxImportBytes>>30)
	// ErrServerFull: not enough free space on this server's disk.
	ErrServerFull = errors.New("not enough free space on the server's disk")
)

// MailboxRequest asks for the mail of one mailbox in one snapshot.
type MailboxRequest struct {
	Snapshot string
	// StorageID is the mailbox's storage id in the snapshot.
	StorageID string
	// Folder is the new top folder.
	Folder string
	// WorkDir is where the zip is written (in a new folder inside it,
	// named mailbox-…).
	WorkDir string
}

// MailboxProgress tells how much was fetched so far.
type MailboxProgress struct {
	Messages int
	Bytes    int64
}

// MailboxArchive is the zip with a mailbox's mail.
type MailboxArchive struct {
	// Zip is the zip's path; its folder (inside WorkDir) is the caller's
	// to remove.
	Zip  string
	Size int64
	// Messages went into the zip; Bytes is their size as stored.
	Messages int
	Bytes    int64
	Folders  int
	// Deleted were flagged as deleted and left out; TooLarge were left out
	// for their size; Unindexed had no entry in the index (they go to
	// INBOX, without flags, with the time of their file).
	Deleted   int
	TooLarge  int
	Unindexed int
	// Renamed folders got another name than in the backup: theirs was
	// taken or too long below the new folder.
	Renamed int
	// NoIndex: the snapshot's index could not be read; every message is
	// unindexed.
	NoIndex bool
}

// CheckMailboxRequest checks a request before anything is read from the
// target.
func CheckMailboxRequest(req MailboxRequest) error {
	switch {
	case !mailconfig.ValidStorageID(req.StorageID):
		return errors.New("not a valid mailbox")
	case req.Snapshot == "":
		return errors.New("no backup chosen")
	case !filepath.IsAbs(req.WorkDir):
		return errors.New("the work folder must be an absolute path")
	}
	name, err := storage.NormalizeFolderName(req.Folder)
	if err != nil || name != req.Folder || len(name) > maxRestoreTop || strings.Contains(name, storage.Separator) || strings.EqualFold(name, storage.Inbox) {
		return errors.New("not a valid name for the new folder")
	}
	return nil
}

// RestoreMailbox fetches the mail of one mailbox from a snapshot on r and
// writes the zip. progress, if set, is called every few seconds and at the
// end.
func RestoreMailbox(ctx context.Context, r *repo.Repo, req MailboxRequest, progress func(MailboxProgress)) (*MailboxArchive, error) {
	if err := CheckMailboxRequest(req); err != nil {
		return nil, err
	}
	snap, err := r.Snapshot(ctx, req.Snapshot)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(snap.Parts, MailDir) {
		return nil, fmt.Errorf("%w: it holds no mail", ErrNoMailboxData)
	}
	work, err := os.MkdirTemp(req.WorkDir, "mailbox-")
	if err != nil {
		return nil, fmt.Errorf("make a work folder: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(work)
		}
	}()
	if progress == nil {
		progress = func(MailboxProgress) {}
	}
	b := &mailboxBuilder{work: work, top: req.Folder, sid: req.StorageID, progress: progress,
		spools: map[int]*folderSpool{}, now: time.Now}
	if err := b.readIndex(ctx, r, snap); err != nil {
		return nil, err
	}
	if err := b.readMessages(ctx, r, req.Snapshot); err != nil {
		return nil, err
	}
	if b.res.Messages == 0 && b.files == 0 {
		return nil, ErrNoMailboxData
	}
	if err := b.writeZip(); err != nil {
		return nil, err
	}
	ok = true
	return &b.res, nil
}

type mailboxBuilder struct {
	work, top, sid string
	progress       func(MailboxProgress)
	now            func() time.Time

	idx     *storage.BackupIndex
	spools  map[int]*folderSpool // by index into idx.Folders; -1 is INBOX for unindexed messages
	open    int                  // spools with an open file
	uses    int64                // counts adds, for the least recently used spool
	files   int                  // message files seen
	spooled int64                // bytes in the spools
	written int64                // bytes written to the work folder
	checked int64                // written when free space was last checked
	last    time.Time            // last progress report
	res     MailboxArchive
}

// folderSpool is the mbox file of one folder while messages are read; f
// and w are nil while it is closed.
type folderSpool struct {
	path  string
	f     *os.File
	w     *bufio.Writer
	count int
	used  int64
}

// readIndex restores the snapshot's mail index into the work folder and
// reads the mailbox from it; without one, every message is unindexed.
func (b *mailboxBuilder) readIndex(ctx context.Context, r *repo.Repo, snap *repo.Snapshot) error {
	dir := filepath.Join(b.work, "index")
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := b.needSpace(); err != nil {
		return err
	}
	// The index of every mailbox can be large: only fetch it if it fits
	// with restoreMinFree to spare.
	size, err := indexSize(ctx, snap)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("look up the mail index: %w", err)
	}
	if size > 0 {
		if err := b.needSpaceFor(size); err != nil {
			return err
		}
	}
	_, err = r.RestoreFiles(ctx, snap.ID, root, repo.RestoreOptions{Filter: repo.Under(MailDir + "/" + mailDB), Strip: MailDir})
	if errors.Is(err, repo.ErrNothingSelected) {
		err = nil // no index in the backup: handled below
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("fetch the mail index: %w", err)
	}
	if err := b.needSpace(); err != nil {
		return err
	}
	file := filepath.Join(dir, mailDB)
	if fi, err := os.Lstat(file); err != nil || !fi.Mode().IsRegular() {
		b.res.NoIndex = true
		slog.Warn("the backup has no mail index; the restored messages go to INBOX without their flags")
		return nil
	}
	idx, err := storage.ReadBackupIndex(ctx, file, b.sid)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		b.res.NoIndex = true
		slog.Warn("the mail index of the backup could not be read; the restored messages go to INBOX without their flags", "err", err)
		return nil
	}
	b.idx = idx
	return nil
}

// readMessages streams the mailbox's message files out of the snapshot and
// appends each to the mbox spool of its folders.
func (b *mailboxBuilder) readMessages(ctx context.Context, r *repo.Repo, snapshot string) error {
	dir := MailDir + "/messages/" + b.sid
	pr, pw := io.Pipe()
	var wg sync.WaitGroup
	var restoreErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, restoreErr = r.RestoreTar(ctx, snapshot, pw, repo.RestoreOptions{Filter: repo.Under(dir)})
		// A mailbox without messages in the backup selects nothing: no
		// messages to restore (the caller says so), not a broken stream.
		if errors.Is(restoreErr, repo.ErrNothingSelected) {
			restoreErr = nil
		}
		pw.CloseWithError(restoreErr)
	}()
	err := b.readTar(pr, dir)
	pr.CloseWithError(errors.New("stopped reading"))
	wg.Wait()
	if err != nil {
		b.closeSpools()
	}
	if err == nil && restoreErr != nil {
		err = restoreErr
	}
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (b *mailboxBuilder) readTar(r io.Reader, dir string) error {
	tr := tar.NewReader(r)
	msg := &messageBody{path: filepath.Join(b.work, "message")}
	defer msg.close()
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		name := path.Base(hdr.Name)
		if hdr.Name != dir+"/"+name || !storage.ValidFileName(name) {
			continue
		}
		b.files++
		if hdr.Size > maxRestoreMessage || hdr.Size < 0 {
			b.res.TooLarge++
			continue
		}
		if err := msg.load(tr, hdr.Size); err != nil {
			return err
		}
		b.res.Bytes += hdr.Size
		var metas []storage.BackupMessage
		if b.idx != nil {
			metas = b.idx.Messages[name]
		}
		if len(metas) == 0 {
			b.res.Unindexed++
			if err := b.add(-1, msg, hdr.ModTime, nil); err != nil {
				return err
			}
		}
		for _, m := range metas {
			if m.Deleted() {
				b.res.Deleted++
				continue
			}
			if err := b.add(m.Folder, msg, m.Date, m.Flags); err != nil {
				return err
			}
		}
		b.report(false)
	}
	b.report(true)
	return nil
}

// messageBody holds the message being restored, which may go into several
// folders (a copy shares its file). Small messages stay in memory; larger
// ones go to a file in the work folder, so a restore needs little memory
// whatever the size of a message (up to maxRestoreMessage).
type messageBody struct {
	path string
	buf  []byte
	f    *os.File
	size int64
	file bool // the body is in f, not in buf
}

// messageInMemory: messages up to this size are kept in memory.
const messageInMemory = 1 << 20

func (m *messageBody) load(r io.Reader, size int64) error {
	m.size = size
	if size <= messageInMemory {
		m.file = false
		if cap(m.buf) < int(size) {
			m.buf = make([]byte, size, messageInMemory)
		}
		m.buf = m.buf[:size]
		_, err := io.ReadFull(r, m.buf)
		return err
	}
	m.file = true
	if m.f == nil {
		f, err := os.OpenFile(m.path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
		if err != nil {
			return err
		}
		m.f = f
	}
	if err := m.f.Truncate(0); err != nil {
		return err
	}
	if _, err := m.f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	n, err := io.Copy(m.f, io.LimitReader(r, size))
	if err == nil && n != size {
		err = io.ErrUnexpectedEOF
	}
	return err
}

// reader reads the body from its start.
func (m *messageBody) reader() io.Reader {
	if !m.file {
		return bytes.NewReader(m.buf)
	}
	return io.NewSectionReader(m.f, 0, m.size)
}

func (m *messageBody) close() {
	if m.f != nil {
		m.f.Close()
		os.Remove(m.path)
	}
}

// add appends one message to the spool of a folder.
func (b *mailboxBuilder) add(folder int, msg *messageBody, date time.Time, flags []string) error {
	if b.spooled+msg.size > mailconfig.MaxImportBytes {
		return ErrMailboxTooLarge
	}
	s, err := b.spool(folder)
	if err != nil {
		return err
	}
	if err := transfer.WriteMboxMessage(s.w, msg.reader(), date, flags); err != nil {
		return err
	}
	s.count++
	b.res.Messages++
	b.spooled += msg.size + 128
	return b.wrote(msg.size + 128)
}

// spool returns the open spool of a folder, closing the least recently
// used one when too many are open.
func (b *mailboxBuilder) spool(folder int) (*folderSpool, error) {
	b.uses++
	s := b.spools[folder]
	if s == nil {
		s = &folderSpool{path: filepath.Join(b.work, fmt.Sprintf("folder-%d.mbox", folder+1))}
		b.spools[folder] = s
	}
	s.used = b.uses
	if s.f != nil {
		return s, nil
	}
	if b.open >= maxOpenSpools {
		var lru *folderSpool
		for _, o := range b.spools {
			if o.f != nil && (lru == nil || o.used < lru.used) {
				lru = o
			}
		}
		if err := lru.close(); err != nil {
			return nil, err
		}
		b.open--
	}
	flag := os.O_WRONLY | os.O_APPEND | os.O_CREATE
	if s.count == 0 {
		flag |= os.O_EXCL
	}
	f, err := os.OpenFile(s.path, flag, 0o600)
	if err != nil {
		return nil, err
	}
	s.f, s.w = f, bufio.NewWriterSize(f, spoolBuffer)
	b.open++
	return s, nil
}

// close flushes and closes a spool's file.
func (s *folderSpool) close() error {
	if s.f == nil {
		return nil
	}
	err := s.w.Flush()
	if cerr := s.f.Close(); err == nil {
		err = cerr
	}
	s.f, s.w = nil, nil
	return err
}

func (b *mailboxBuilder) closeSpools() {
	for _, s := range b.spools {
		s.close()
	}
	b.open = 0
}

// wrote counts bytes written to the work folder and checks the free space
// every restoreSpaceEvery bytes.
func (b *mailboxBuilder) wrote(n int64) error {
	b.written += n
	if b.written-b.checked < restoreSpaceEvery {
		return nil
	}
	return b.needSpace()
}

// needSpace stops the work before the disk gets full.
func (b *mailboxBuilder) needSpace() error {
	b.checked = b.written
	return b.needSpaceFor(0)
}

// needSpaceFor: the disk has room for n more bytes with restoreMinFree to
// spare.
func (b *mailboxBuilder) needSpaceFor(n int64) error {
	if free, ok := FreeSpace(b.work); ok && free-n < restoreMinFree {
		return fmt.Errorf("%w (%d MB left)", ErrServerFull, free>>20)
	}
	return nil
}

// FreeSpace returns the bytes available to this user on the file system
// of dir; false if it cannot tell.
func FreeSpace(dir string) (int64, bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, false
	}
	return int64(st.Bavail) * int64(st.Bsize), true
}

// indexSize returns the size of mail/mail.db in the snapshot, 0 if it has
// none. Entries come in tree order, so the search stops at the messages,
// which follow the index.
func indexSize(ctx context.Context, snap *repo.Snapshot) (int64, error) {
	want := MailDir + "/" + mailDB
	for e, err := range snap.Entries(ctx) {
		if err != nil {
			return 0, err
		}
		switch {
		case e.Path == want:
			return e.Size, nil
		case e.Path > want && strings.HasPrefix(e.Path, MailDir+"/"):
			return 0, nil
		}
	}
	return 0, nil
}

// report passes the progress on, at most every two seconds (final: now).
func (b *mailboxBuilder) report(final bool) {
	now := b.now()
	if !final && now.Sub(b.last) < 2*time.Second {
		return
	}
	b.last = now
	b.progress(MailboxProgress{Messages: b.res.Messages, Bytes: b.res.Bytes})
}

// restoredName is the name of a folder below the new folder, unique among
// used (lower case) and at most maxRestoreName bytes; renamed tells
// whether it differs from the folder's own name there.
func (b *mailboxBuilder) restoredName(name string, used map[string]bool) (out string, renamed bool) {
	levels := strings.Split(name, storage.Separator)
	if len(levels) > maxRestoreDepth {
		levels = append(levels[:maxRestoreDepth-1], strings.Join(levels[maxRestoreDepth-1:], " - "))
	}
	parent := b.top + storage.Separator + strings.Join(levels[:len(levels)-1], storage.Separator)
	if len(levels) > 1 {
		parent += storage.Separator
	}
	leaf := levels[len(levels)-1]
	// When the parents leave too little room, the folder goes directly
	// below the new folder.
	if maxRestoreName-len(parent) < 32 {
		parent, leaf, renamed = b.top+storage.Separator, strings.Join(levels, " - "), true
	}
	for i := 1; i <= 10_000; i++ {
		suffix := ""
		if i > 1 {
			suffix = fmt.Sprintf(" (%d)", i)
		}
		l := leaf
		if room := maxRestoreName - len(parent) - len(suffix); len(l) > room {
			l = strings.TrimSpace(cutUTF8(l, room))
		}
		if l == "" {
			l = "Folder"
		}
		out = parent + l + suffix
		if _, err := storage.NormalizeFolderName(out); err == nil && !used[strings.ToLower(out)] {
			used[strings.ToLower(out)] = true
			return out, renamed || l != leaf || i > 1
		}
	}
	// Not reached with names the mail service takes; a bound in case its
	// rules change: a plain numbered folder below the new folder.
	for n := len(used) + 1; ; n++ {
		out = b.top + storage.Separator + fmt.Sprintf("Folder %d", n)
		if !used[strings.ToLower(out)] {
			used[strings.ToLower(out)] = true
			return out, true
		}
	}
}

// cutUTF8 returns the longest start of s of at most n bytes that does not
// split a character.
func cutUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// writeZip puts the spools together into the zip, folder by folder,
// removing each spool once it is in.
func (b *mailboxBuilder) writeZip() error {
	b.closeSpools()
	out := filepath.Join(b.work, restoreArchiveName)
	f, err := os.OpenFile(out, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	cw := &countingWriter{w: f, check: func(n, total int64) error {
		if total > mailconfig.MaxImportBytes {
			return ErrMailboxTooLarge
		}
		return b.wrote(n)
	}}
	z := transfer.NewExportZip(cw, b.now())
	// The new folder itself, so it exists even if a client lists only
	// what is subscribed.
	if err := z.Folder(b.top, true, 0, nil); err != nil {
		return err
	}
	type folder struct {
		idx  int
		name string
	}
	var order []folder
	if b.idx != nil {
		for i, fl := range b.idx.Folders {
			order = append(order, folder{i, fl.Name})
		}
	}
	if _, ok := b.spools[-1]; ok {
		order = append(order, folder{-1, storage.Inbox})
	}
	used := map[string]bool{strings.ToLower(b.top): true}
	for _, fl := range order {
		name, renamed := b.restoredName(fl.name, used)
		if renamed {
			b.res.Renamed++
		}
		s := b.spools[fl.idx]
		if s == nil {
			if err := z.Folder(name, true, 0, nil); err != nil {
				return err
			}
			continue
		}
		if err := b.zipSpool(z, name, s); err != nil {
			return err
		}
		b.res.Folders++
	}
	if err := z.Close(); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	b.res.Zip, b.res.Size = out, cw.n
	return nil
}

// zipSpool adds one folder's spool to the zip and removes the spool.
func (b *mailboxBuilder) zipSpool(z *transfer.ExportZip, name string, s *folderSpool) error {
	defer os.Remove(s.path)
	f, err := os.Open(s.path)
	if err != nil {
		return err
	}
	defer f.Close()
	return z.Folder(name, true, s.count, f)
}

// countingWriter counts what goes through it and calls check after each
// write with the bytes of the write and the total.
type countingWriter struct {
	w     io.Writer
	n     int64
	check func(n, total int64) error
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	if err == nil && c.check != nil {
		err = c.check(int64(n), c.n)
	}
	return n, err
}

// SnapshotMailboxes reads the snapshot's mail/config.json and returns the
// storage id of every mailbox by its address (lower case). What it reads is
// untrusted: at most maxMailConfig bytes, only addresses and storage ids,
// and only storage ids of the right form. A snapshot without the file
// gives an empty map.
func SnapshotMailboxes(ctx context.Context, r *repo.Repo, snapshot string) (map[string]string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	name := MailDir + "/" + MailConfigFile
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() {
		_, err := r.RestoreTar(ctx, snapshot, pw, repo.RestoreOptions{Filter: repo.Under(name)})
		if errors.Is(err, repo.ErrNothingSelected) {
			err = nil
		}
		pw.CloseWithError(err)
		done <- err
	}()
	out, found, err := readMailConfig(pr, name)
	// Stop the restore if the stream was not read to its end.
	cancel()
	pr.CloseWithError(errors.New("stopped reading"))
	rerr := <-done
	switch {
	case err != nil && rerr != nil && !found:
		return nil, rerr // the stream broke because the restore failed
	case err != nil:
		return nil, err
	case !found && rerr != nil:
		return nil, rerr
	}
	return out, nil
}

// readMailConfig reads the mail settings name from a tar stream; found
// tells whether the stream held them.
func readMailConfig(r io.Reader, name string) (out map[string]string, found bool, _ error) {
	out = map[string]string{}
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return out, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		if hdr.Typeflag != tar.TypeReg || hdr.Name != name {
			continue
		}
		if hdr.Size > maxMailConfig || hdr.Size < 0 {
			return nil, true, errors.New("the mail settings in the backup are too large")
		}
		var cfg struct {
			Mailboxes []struct {
				StorageID string `json:"storage_id"`
				Address   string `json:"address"`
			} `json:"mailboxes"`
		}
		if err := json.NewDecoder(io.LimitReader(tr, maxMailConfig)).Decode(&cfg); err != nil {
			return nil, true, fmt.Errorf("the mail settings in the backup cannot be read: %w", err)
		}
		for _, m := range cfg.Mailboxes {
			addr := strings.ToLower(strings.TrimSpace(m.Address))
			if !mailconfig.ValidStorageID(m.StorageID) || addr == "" || len(addr) > 320 || !utf8.ValidString(addr) {
				continue
			}
			if _, dup := out[addr]; !dup {
				out[addr] = m.StorageID
			}
		}
		return out, true, nil
	}
}
