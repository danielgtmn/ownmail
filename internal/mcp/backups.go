package mcp

import (
	"context"
	"fmt"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/danielgtmn/ownmail/internal/control"
)

// Backups (#9, as ownpanel's backup tools): a program can see the state of
// backups, their runs and the backups on a target, start a backup, leave a
// mailbox out of backups, list the backups a mailbox can be restored from
// and follow a restore. internal/control decides who may: reading works
// with a read-only token, starting a backup and leaving a mailbox out need
// a token that may change.
//
// Not here, on purpose:
//   - adding a target or changing where one leads, and testing new
//     settings: a target is where every mailbox's mail goes, so a token
//     could copy all mail out (control refuses tokens);
//   - the recovery key: it opens every backup and is only handed to an
//     administrator signed in with a password;
//   - starting a restore: it fills a mailbox with mail from a backup,
//     which access tokens never do (as with imports); control refuses
//     tokens, and a tool that always fails would only mislead. Restores
//     are started in the web interface; get_mailbox_restore follows them.
//
// No output carries credentials or the recovery key: targets are shown by
// their description, which control builds without credentials.

type backupRunInfo struct {
	ID         string `json:"id" jsonschema:"id of the run"`
	Trigger    string `json:"trigger" jsonschema:"schedule or manual (asked for with run_backup_now or in the web interface)"`
	Status     string `json:"status" jsonschema:"succeeded or failed"`
	StartedAt  string `json:"started_at" jsonschema:"RFC 3339 (UTC)"`
	FinishedAt string `json:"finished_at" jsonschema:"RFC 3339 (UTC)"`
	SnapshotID string `json:"snapshot_id,omitempty" jsonschema:"id of the backup it made"`
	Files      int64  `json:"files" jsonschema:"files in the backup"`
	Bytes      int64  `json:"bytes" jsonschema:"size of all files in the backup"`
	NewBytes   int64  `json:"new_bytes" jsonschema:"bytes that were not on the target yet"`
	Uploaded   int64  `json:"uploaded" jsonschema:"bytes sent to the target (compressed, encrypted)"`
	Pruned     int    `json:"pruned" jsonschema:"old backups removed afterwards by the rule which backups are kept"`
	Error      string `json:"error,omitempty" jsonschema:"why it failed, or a problem after a backup that worked"`
	Skipped    int64  `json:"skipped,omitempty" jsonschema:"files left out because they could not be read (the rest is saved)"`
	// SkippedFirst names the first few left-out files, with the reason.
	SkippedFirst      []string         `json:"skipped_first,omitempty" jsonschema:"the first few left-out files: path (reason)"`
	Parts             []backupPartInfo `json:"parts" jsonschema:"size of each part it backed up (empty for a failed run)"`
	ExcludedMailboxes int              `json:"excluded_mailboxes" jsonschema:"mailboxes left out of this backup because they are set to be left out of backups"`
}

type backupPartInfo struct {
	Name     string `json:"name" jsonschema:"server (database and key), mail or certificates"`
	Files    int64  `json:"files"`
	Bytes    int64  `json:"bytes" jsonschema:"size of its files"`
	NewBytes int64  `json:"new_bytes" jsonschema:"bytes of it that were not on the target yet"`
}

type backupProgressInfo struct {
	Part      string   `json:"part" jsonschema:"the part being backed up: server, mail or certificates"`
	Done      []string `json:"done" jsonschema:"the parts backed up already"`
	Files     int64    `json:"files" jsonschema:"files read so far"`
	Bytes     int64    `json:"bytes" jsonschema:"size of the files read so far"`
	NewBytes  int64    `json:"new_bytes" jsonschema:"bytes so far that were not on the target yet"`
	Uploaded  int64    `json:"uploaded" jsonschema:"bytes sent to the target so far"`
	UpdatedAt string   `json:"updated_at" jsonschema:"when this was reported, RFC 3339 (UTC)"`
}

func backupRunInfoOf(r *control.BackupRun) *backupRunInfo {
	if r == nil {
		return nil
	}
	v := &backupRunInfo{ID: r.ID, Trigger: r.Trigger, Status: r.Status, StartedAt: stamp(r.StartedAt),
		FinishedAt: stamp(r.FinishedAt), SnapshotID: r.SnapshotID, Files: r.Files, Bytes: r.Bytes,
		NewBytes: r.NewBytes, Uploaded: r.Uploaded, Pruned: r.Pruned, Error: r.Error, Skipped: r.Skipped,
		Parts: []backupPartInfo{}, ExcludedMailboxes: r.ExcludedMailboxes}
	for _, f := range r.SkippedFirst {
		v.SkippedFirst = append(v.SkippedFirst, f.Path+" ("+f.Reason+")")
	}
	for _, p := range r.Parts {
		v.Parts = append(v.Parts, backupPartInfo{Name: p.Name, Files: p.Files, Bytes: p.Bytes, NewBytes: p.NewBytes})
	}
	return v
}

type backupTargetInfo struct {
	ID             string              `json:"id" jsonschema:"target id; pass it to list_backup_runs, list_backup_snapshots or run_backup_now"`
	Name           string              `json:"name" jsonschema:"name given in the web interface"`
	Type           string              `json:"type" jsonschema:"s3, sftp or local (a folder on this server)"`
	Description    string              `json:"description" jsonschema:"where the backups go, without credentials"`
	RestoreOnly    bool                `json:"restore_only" jsonschema:"the target holds backups of another server: it is only read, to restore mailboxes, never backed up to"`
	Times          []string            `json:"times" jsonschema:"daily times of scheduled backups (server time); empty: only when asked"`
	AlertAfterDays int                 `json:"alert_after_days" jsonschema:"after how many days without a backup that worked the target counts as overdue; 0: never"`
	Retention      string              `json:"retention" jsonschema:"which backups are kept"`
	Parts          []string            `json:"parts" jsonschema:"what is backed up: server (database and key, always), mail, certificates"`
	NextRun        string              `json:"next_run,omitempty" jsonschema:"next scheduled backup, RFC 3339 (UTC)"`
	LastRun        *backupRunInfo      `json:"last_run,omitempty" jsonschema:"the newest run"`
	LastSuccess    *backupRunInfo      `json:"last_success,omitempty" jsonschema:"the newest run that worked"`
	Overdue        bool                `json:"overdue" jsonschema:"no backup worked for longer than alert_after_days"`
	Running        bool                `json:"running" jsonschema:"a backup to this target runs now"`
	Requested      bool                `json:"requested" jsonschema:"a backup was asked for and starts when the one under way ends"`
	Progress       *backupProgressInfo `json:"progress,omitempty" jsonschema:"how far the backup that runs now is (missing right after it started)"`
	// ExpectedFiles is set while a backup runs.
	ExpectedFiles *int64 `json:"expected_files,omitempty" jsonschema:"while a backup runs: files of the last backup that worked, to compare with progress.files"`
	CheckedAt     string `json:"checked_at,omitempty" jsonschema:"when the connection to the target was last tested, RFC 3339 (UTC)"`
	CheckError    string `json:"check_error,omitempty" jsonschema:"what the last test of the connection found wrong"`
}

func backupTargetInfoOf(t control.BackupTarget) backupTargetInfo {
	v := backupTargetInfo{ID: t.ID, Name: t.Name, Type: t.Type, Description: t.Description, RestoreOnly: t.RestoreOnly,
		Times: nonNil(t.Schedule.Times), AlertAfterDays: t.Schedule.AlertAfterDays, Retention: retentionText(t.Retention),
		Parts: nonNil(t.Parts), NextRun: rfc3339(t.NextRun), LastRun: backupRunInfoOf(t.LastRun), LastSuccess: backupRunInfoOf(t.LastSuccess),
		Overdue: t.Overdue, Running: t.Running != nil, Requested: t.Requested, CheckedAt: rfc3339(t.CheckedAt), CheckError: t.CheckError}
	if r := t.Running; r != nil {
		v.ExpectedFiles = r.ExpectedFiles
		if p := r.Progress; p != nil {
			v.Progress = &backupProgressInfo{Part: p.Part, Done: nonNil(p.Done), Files: p.Files, Bytes: p.Bytes, NewBytes: p.NewBytes,
				Uploaded: p.Uploaded, UpdatedAt: stamp(p.UpdatedAt)}
		}
	}
	return v
}

func retentionText(r control.BackupRetention) string {
	return fmt.Sprintf("newest %d, %d daily, %d weekly, %d monthly", r.Last, r.Daily, r.Weekly, r.Monthly)
}

type backupStatusOutput struct {
	Scheduled              bool               `json:"scheduled" jsonschema:"whether this server runs scheduled backups and backups asked for"`
	RecoveryKeyUnconfirmed bool               `json:"recovery_key_unconfirmed" jsonschema:"no administrator confirmed yet that the recovery key is kept somewhere safe; tell the user to do it in the web interface"`
	Targets                []backupTargetInfo `json:"targets"`
}

type backupTargetIDInput struct {
	Target string `json:"target" jsonschema:"id of the backup target, from backup_status"`
}

type backupRunsInput struct {
	Target string `json:"target" jsonschema:"id of the backup target, from backup_status"`
	Limit  int    `json:"limit,omitempty" jsonschema:"how many runs, newest first, 1 to 100; default 20"`
}

type backupRunsOutput struct {
	Runs []backupRunInfo `json:"runs" jsonschema:"newest first"`
}

type backupSnapshotInfo struct {
	ID    string   `json:"id" jsonschema:"id of the backup"`
	Time  string   `json:"time" jsonschema:"when it was made, RFC 3339 (UTC)"`
	Host  string   `json:"host" jsonschema:"server it was made on"`
	Parts []string `json:"parts" jsonschema:"what it holds"`
	Files int64    `json:"files"`
	Bytes int64    `json:"bytes" jsonschema:"size of all files"`
	Error string   `json:"error,omitempty" jsonschema:"set when its list of files could not be read"`
}

type backupSnapshotsOutput struct {
	Snapshots []backupSnapshotInfo `json:"snapshots" jsonschema:"newest first"`
}

type runBackupOutput struct {
	Target backupTargetInfo `json:"target"`
}

type mailboxBackupExcludedInput struct {
	ID       string `json:"id" jsonschema:"mailbox id from list_mailboxes"`
	Excluded bool   `json:"excluded" jsonschema:"true leaves the mailbox out of backups made from now on; false backs it up again from the next backup on"`
}

type mailboxBackupExclusionOutput struct {
	Mailbox                mailboxInfo `json:"mailbox"`
	BackupExcluded         bool        `json:"backup_excluded" jsonschema:"whether the mailbox's mail, calendars and contacts are left out of backups"`
	BackupExclusionOffered bool        `json:"backup_exclusion_offered" jsonschema:"whether leaving it out matters: a target backs up mail, or it is left out already"`
}

type mailboxBackupInfo struct {
	Target      string `json:"target" jsonschema:"id of the backup target"`
	TargetName  string `json:"target_name" jsonschema:"name of the backup target"`
	Snapshot    string `json:"snapshot" jsonschema:"id of the backup"`
	Time        string `json:"time" jsonschema:"when the backup was made, RFC 3339 (UTC)"`
	OtherServer bool   `json:"other_server" jsonschema:"the backup is from another server; the mailbox was found there by its address"`
}

type mailboxBackupFailInfo struct {
	TargetName string `json:"target_name"`
	Error      string `json:"error" jsonschema:"why its backups could not be listed"`
}

type mailboxBackupsOutput struct {
	Backups     []mailboxBackupInfo     `json:"backups" jsonschema:"backups the mailbox can be restored from, newest first"`
	Unavailable []mailboxBackupFailInfo `json:"unavailable" jsonschema:"backup targets whose backups could not be listed"`
}

type mailRestoreInfo struct {
	Address      string `json:"address" jsonschema:"the mailbox"`
	State        string `json:"state" jsonschema:"fetching (mail is fetched from the backup), handover (handed to the mail server), importing (put into the mailbox), done, failed or cancelled"`
	TargetName   string `json:"target_name" jsonschema:"backup target"`
	Snapshot     string `json:"snapshot" jsonschema:"backup id"`
	SnapshotTime string `json:"snapshot_time" jsonschema:"when the backup was made, RFC 3339 (UTC)"`
	Folder       string `json:"folder" jsonschema:"the new folder; the backup's folders are below it"`
	Fetched      int    `json:"fetched" jsonschema:"messages fetched from the backup so far"`
	Messages     int    `json:"messages" jsonschema:"messages to restore, once known"`
	Copied       int    `json:"copied" jsonschema:"messages put into the mailbox"`
	Skipped      int    `json:"skipped" jsonschema:"messages already in the folder from an earlier restore"`
	Failed       int    `json:"failed" jsonschema:"messages that could not be restored"`
	LeftOut      int    `json:"left_out" jsonschema:"messages of the backup left out (marked as deleted, or too large)"`
	Renamed      int    `json:"renamed,omitempty" jsonschema:"folders that got another name below the new folder, as theirs was taken or too long"`
	Error        string `json:"error,omitempty" jsonschema:"why it failed"`
	StartedBy    string `json:"started_by" jsonschema:"who started it"`
	StartedAt    string `json:"started_at" jsonschema:"RFC 3339 (UTC)"`
	FinishedAt   string `json:"finished_at,omitempty" jsonschema:"RFC 3339 (UTC)"`
}

type mailRestoreOutput struct {
	Restore *mailRestoreInfo `json:"restore" jsonschema:"the restore under way or the last one; null if there was none since OwnMail started"`
}

func mailRestoreInfoOf(r control.MailRestore) *mailRestoreInfo {
	return &mailRestoreInfo{Address: r.Address, State: r.State, TargetName: r.TargetName, Snapshot: r.Snapshot,
		SnapshotTime: stamp(r.SnapshotTime), Folder: r.Folder, Fetched: r.Fetched, Messages: r.Messages, Copied: r.Copied,
		Skipped: r.Skipped, Failed: r.Failed, LeftOut: r.LeftOut, Renamed: r.Renamed, Error: r.Error, StartedBy: r.StartedBy,
		StartedAt: stamp(r.StartedAt), FinishedAt: rfc3339(r.FinishedAt)}
}

func addBackupTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:  "backup_status",
		Title: "Backup status",
		Description: "Show the backup targets of this server: where backups go, what they hold, when they run, which are " +
			"kept, the last run (with the size of each part) and the last one that worked, whether one runs now and how " +
			"far it is, and whether a target is overdue. Credentials and the recovery key are never shown. Targets are " +
			"added and changed in the web interface.",
		Annotations: annotations("Backup status", true, false, true),
	}, func(ctx context.Context, c call, _ noInput) (backupStatusOutput, error) {
		st, err := svc.BackupStatus(ctx, c.actor)
		if err != nil {
			return backupStatusOutput{}, err
		}
		out := backupStatusOutput{Scheduled: st.Scheduled, RecoveryKeyUnconfirmed: st.RecoveryKeyUnconfirmed, Targets: []backupTargetInfo{}}
		for _, t := range st.Targets {
			out.Targets = append(out.Targets, backupTargetInfoOf(t))
		}
		return out, nil
	})

	add(s, &sdk.Tool{
		Name:        "list_backup_runs",
		Title:       "List the backup runs of a target",
		Description: "List the backups that ran to a backup target, newest first, with their result, size and errors.",
		Annotations: annotations("List the backup runs of a target", true, false, true),
	}, func(ctx context.Context, c call, in backupRunsInput) (backupRunsOutput, error) {
		list, err := svc.BackupRuns(ctx, c.actor, in.Target, in.Limit)
		if err != nil {
			return backupRunsOutput{}, err
		}
		out := backupRunsOutput{Runs: []backupRunInfo{}}
		for i := range list {
			out.Runs = append(out.Runs, *backupRunInfoOf(&list[i]))
		}
		return out, nil
	})

	add(s, &sdk.Tool{
		Name:  "list_backup_snapshots",
		Title: "List backups on a target",
		Description: "List the backups stored on a backup target, newest first. It connects to the target, so it can " +
			"take a while.",
		Annotations: annotations("List backups on a target", true, false, true),
	}, func(ctx context.Context, c call, in backupTargetIDInput) (backupSnapshotsOutput, error) {
		list, err := svc.BackupSnapshots(ctx, c.actor, in.Target)
		if err != nil {
			return backupSnapshotsOutput{}, err
		}
		out := backupSnapshotsOutput{Snapshots: []backupSnapshotInfo{}}
		for _, sn := range list {
			out.Snapshots = append(out.Snapshots, backupSnapshotInfo{ID: sn.ID, Time: stamp(sn.Time), Host: sn.Host,
				Parts: nonNil(sn.Parts), Files: sn.Files, Bytes: sn.Bytes, Error: sn.Error})
		}
		return out, nil
	})

	add(s, &sdk.Tool{
		Name:  "run_backup_now",
		Title: "Back up now",
		Description: "Start a backup to a backup target now, of the parts it backs up, or right after the backup under " +
			"way. It runs in the background; backup_status shows it running and then its result, list_backup_runs " +
			"its run.",
		Annotations: annotations("Back up now", false, false, false),
	}, func(ctx context.Context, c call, in backupTargetIDInput) (runBackupOutput, error) {
		t, err := svc.RunBackupNow(ctx, c.actor, in.Target)
		if err != nil {
			return runBackupOutput{}, err
		}
		return runBackupOutput{Target: backupTargetInfoOf(t)}, nil
	})

	add(s, &sdk.Tool{
		Name:  "set_mailbox_backup_excluded",
		Title: "Leave a mailbox out of backups",
		Description: "Leave a mailbox's mail, calendars and contacts out of every backup made from now on, or back them " +
			"up again. While it is left out, they can't be restored from backups made from then on; backups made " +
			"before keep what they hold. Only call it with excluded true when the user asked for it. Safe to repeat. " +
			"Returns the mailbox and whether it is left out.",
		Annotations: annotations("Leave a mailbox out of backups", false, true, true),
	}, func(ctx context.Context, c call, in mailboxBackupExcludedInput) (mailboxBackupExclusionOutput, error) {
		m, err := svc.SetMailboxBackupExcluded(ctx, c.actor, in.ID, in.Excluded)
		return mailboxBackupExclusionOutput{Mailbox: mailboxInfoOf(m), BackupExcluded: m.BackupExcluded,
			BackupExclusionOffered: m.BackupExclusionOffered}, err
	})

	add(s, &sdk.Tool{
		Name:  "list_mailbox_backups",
		Title: "List the backups of a mailbox",
		Description: "List the backups a mailbox's mail can be restored from (backups with mail made after the mailbox " +
			"was created, and backups of another server with a mailbox of the same address), newest first. Reading " +
			"the backup targets may take a while. Restoring is started by the user in the web interface.",
		Annotations: annotations("List the backups of a mailbox", true, false, true),
	}, func(ctx context.Context, c call, in mailboxIDInput) (mailboxBackupsOutput, error) {
		list, err := svc.MailboxBackupList(ctx, c.actor, in.ID)
		if err != nil {
			return mailboxBackupsOutput{}, err
		}
		out := mailboxBackupsOutput{Backups: []mailboxBackupInfo{}, Unavailable: []mailboxBackupFailInfo{}}
		for _, b := range list.Backups {
			out.Backups = append(out.Backups, mailboxBackupInfo{Target: b.Target, TargetName: b.TargetName, Snapshot: b.Snapshot,
				Time: stamp(b.Time), OtherServer: b.OtherServer})
		}
		for _, u := range list.Unavailable {
			out.Unavailable = append(out.Unavailable, mailboxBackupFailInfo{TargetName: u.TargetName, Error: u.Error})
		}
		return out, nil
	})

	add(s, &sdk.Tool{
		Name:        "get_mailbox_restore",
		Title:       "Show a mailbox's restore",
		Description: "Show how the restore of a mailbox from a backup is going, or how the last one ended.",
		Annotations: annotations("Show a mailbox's restore", true, false, true),
	}, func(ctx context.Context, c call, in mailboxIDInput) (mailRestoreOutput, error) {
		r, err := svc.MailRestoreOf(ctx, c.actor, in.ID)
		if err != nil || r == nil {
			return mailRestoreOutput{}, err
		}
		return mailRestoreOutput{Restore: mailRestoreInfoOf(*r)}, nil
	})
}
