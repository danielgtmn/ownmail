package control

import (
	"context"
	"crypto/x509"
	"errors"
	"log/slog"
	"net"
	"strings"
	"syscall"
	"unicode"

	"github.com/ownlabs-dev/depot/s3"

	"github.com/ownlabs-dev/ownmail/internal/backup"
	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	"github.com/ownlabs-dev/ownmail/internal/backup/target"
)

// Problems with a backup target, sorted into codes where they happen
// (backupCode) and told to people in plain words (targetProblem). The
// error text itself is technical (addresses, library messages) and only
// goes to the server log, without the target's secrets (scrubBackupError).

// Codes of problems with a target and of failed runs.
const (
	codeExists       = "exists"        // set up already
	codeNoRepository = "no_repository" // not set up
	codeWrongKey     = "wrong_key"     // the recovery key does not fit
	codeLocked       = "locked"        // another backup or clean-up runs
	codeDamaged      = "damaged"       // data on the target is damaged or unknown
	codeRemoved      = "objects_removed"
	codeNotFound     = "not_found" // no such backup, or not what was asked for in it

	// Codes of a restore on this server.
	codeNoMail     = "no_mail"     // the backup holds no mail of the mailbox
	codeServerFull = "server_full" // not enough space on this server for the restore
	codeTooLarge   = "too_large"   // more than a restore can take

	codeUnreachable = "unreachable"     // address not found or not reachable
	codeTimeout     = "timeout"         // no answer in time
	codeConnLost    = "connection_lost" // the connection broke off
	codeSignIn      = "sign_in"         // user, password or key refused
	codeHostKey     = "host_key"        // the SFTP server's host key does not match
	codeTLS         = "tls"             // the certificate of the server is not valid
	codeBucket      = "bucket"          // the bucket does not exist
	codeFolder      = "folder"          // the folder on the server does not exist
	codeDenied      = "denied"          // the target refuses the operation
	codeFull        = "full"            // no space left on the target
	codeRefused     = "refused"         // the target answered with another error

	// Codes of runs.
	codeStopped      = "stopped"       // the server stopped during the backup
	codeOtherBackups = "other_backups" // the target holds other backups than when set up
	codeReadData     = "read_data"     // reading the server's data failed
	codePruneFailed  = "prune_failed"  // the backup worked, removing old ones failed
	// codeUnknown marks a run whose problem came without a code; it is not
	// blamed on the target.
	codeUnknown = "unknown"
)

// maxBackupErrorLen bounds error text kept or logged.
const maxBackupErrorLen = 1000

// codedError is an error with one of the codes above.
type codedError struct {
	code string
	err  error
}

func (e *codedError) Error() string { return e.err.Error() }
func (e *codedError) Unwrap() error { return e.err }

// withCode marks err with code.
func withCode(code string, err error) error { return &codedError{code: code, err: err} }

// backupCode sorts an error of the repository or of a connection to a
// target into one of the codes above ("" when it fits none). It looks at
// the error values where the libraries give them and at the text where
// they do not (an SFTP status or an SSH handshake comes only as text).
func backupCode(err error) string {
	if err == nil {
		return ""
	}
	if ce := (*codedError)(nil); errors.As(err, &ce) {
		return ce.code
	}
	switch {
	case errors.Is(err, backup.ErrNoMailboxData):
		return codeNoMail
	case errors.Is(err, backup.ErrMailboxTooLarge):
		return codeTooLarge
	case errors.Is(err, backup.ErrServerFull):
		return codeServerFull
	case errors.Is(err, repo.ErrSnapshotNotFound), errors.Is(err, repo.ErrNothingSelected):
		return codeNotFound
	case errors.Is(err, repo.ErrExists):
		return codeExists
	case errors.Is(err, repo.ErrNoRepository):
		return codeNoRepository
	case errors.Is(err, repo.ErrWrongKey):
		return codeWrongKey
	case errors.Is(err, repo.ErrLocked):
		return codeLocked
	case errors.Is(err, repo.ErrObjectsRemoved):
		return codeRemoved
	case errors.Is(err, repo.ErrFormat):
		return codeDamaged
	case errors.Is(err, context.DeadlineExceeded):
		return codeTimeout
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		return codeFull
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return codeDenied
	}
	var s3err *s3.Error
	if errors.As(err, &s3err) {
		switch s3err.Code {
		case "NoSuchBucket":
			return codeBucket
		case "InvalidAccessKeyId", "SignatureDoesNotMatch", "InvalidToken", "ExpiredToken", "AuthorizationHeaderMalformed":
			return codeSignIn
		case "AccessDenied", "AllAccessDisabled", "AccountProblem":
			return codeDenied
		case "QuotaExceeded", "EntityTooLarge", "InsufficientStorage":
			return codeFull
		}
		switch {
		case s3err.StatusCode == 401:
			return codeSignIn
		case s3err.StatusCode == 403:
			return codeDenied
		case s3err.StatusCode == 507:
			return codeFull
		}
		return codeRefused
	}
	var certErr *x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	var invalidCert x509.CertificateInvalidError
	if errors.As(err, &certErr) || errors.As(err, &hostErr) || errors.As(err, &invalidCert) {
		return codeTLS
	}

	msg := strings.ToLower(err.Error())
	has := func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(msg, s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("is not one of the configured hostkeys", "host key mismatch", "knownhosts: key mismatch"):
		return codeHostKey
	case has("unable to authenticate", "no supported methods remain", "permission denied (publickey", "authentication failed"):
		return codeSignIn
	case has("sftp: root ") && has("no such file", "not a directory"):
		return codeFolder
	}

	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		if dnsErr.IsTimeout {
			return codeTimeout
		}
		return codeUnreachable
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return codeTimeout
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return codeUnreachable
	}
	switch {
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return codeUnreachable
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE), errors.Is(err, net.ErrClosed):
		return codeConnLost
	case has("connection refused", "no such host", "no route to host", "network is unreachable", "sftp: connect:"):
		return codeUnreachable
	case has("i/o timeout", "no answer within", "deadline exceeded"):
		return codeTimeout
	case has("connection lost", "connection reset", "broken pipe", "unexpected eof"):
		return codeConnLost
	case has("certificate"):
		return codeTLS
	case has("no space left", "quota exceeded", "disk quota"):
		return codeFull
	case has("permission denied", "access denied"):
		return codeDenied
	}
	return ""
}

// scrubBackupError makes error text safe to log and keep: the secrets of c
// and the recovery keys are replaced, control characters become spaces,
// and it is cut to maxBackupErrorLen.
func scrubBackupError(text string, c target.Config, keys ...string) string {
	secrets := append([]string{c.SecretAccessKey, c.Password, c.PrivateKey, c.PrivateKeyPassphrase}, keys...)
	for _, secret := range secrets {
		if len(secret) >= 4 {
			text = strings.ReplaceAll(text, secret, "[hidden]")
		}
	}
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
	if len(text) > maxBackupErrorLen {
		text = strings.ToValidUTF8(text[:maxBackupErrorLen], "") + "…"
	}
	return strings.TrimSpace(text)
}

// CodeBackupTarget is the code of every problem with a backup target; the
// parameter "problem" says which one (a key of targetProblems, or
// "unknown").
const CodeBackupTarget = "backup_target"

// targetProblems are the problems with a target, in words for people.
var targetProblems = map[string]struct {
	kind Kind
	msg  string
}{
	codeExists:       {Conflict, "the place already holds backups"},
	codeNoRepository: {Conflict, "there are no backups there: the target is not set up (or the settings point at another place)"},
	codeWrongKey:     {Conflict, "the backups there were made with another recovery key"},
	codeLocked:       {Conflict, "a backup or clean-up is using the target right now; try again later"},
	codeDamaged:      {Unavailable, "data on the target is damaged or was not written by a backup of this kind"},
	codeNotFound:     {NotFound, "that backup is no longer on the target"},
	codeNoMail:       {NotFound, "this backup holds no mail of this mailbox"},
	codeServerFull:   {NoSpace, "there is not enough free space on this server's disk for the restore"},
	codeTooLarge:     {TooLarge, "the mail of this mailbox is larger than one restore can take"},
	codeRemoved:      {Conflict, "a clean-up removed data while the backup ran; nothing was saved, the next backup tries again"},
	codeUnreachable:  {Unavailable, "the address of the target cannot be reached; check the host name or address and the port"},
	codeTimeout:      {Unavailable, "the target did not answer in time"},
	codeConnLost:     {Unavailable, "the connection to the target broke off; try again later"},
	codeSignIn:       {Unavailable, "the target refused the sign-in; check the user name, password or key"},
	codeHostKey:      {Unavailable, "the server's host key does not match the one given; check the host key"},
	codeTLS:          {Unavailable, "the target's certificate is not valid for its address"},
	codeBucket:       {Unavailable, "the bucket does not exist; check its name and the region"},
	codeFolder:       {Unavailable, "the folder does not exist; create it first or check the path"},
	codeDenied:       {Unavailable, "the target does not allow this; check the permissions of the account, key or folder"},
	codeFull:         {Unavailable, "there is no space left on the target"},
	codeRefused:      {Unavailable, "the target refused the request; check its settings"},
	codeStopped:      {Unavailable, "the backup was stopped before it was done (the server stopped)"},
	codeOtherBackups: {Conflict, "the target holds other backups than when it was set up; were its settings changed?"},
	codeReadData:     {Internal, "the server's data could not be read for the backup"},
}

// targetProblem returns what to tell people about a problem with code. An
// unknown code gets a general message.
func targetProblem(code string) (Kind, string) {
	if p, ok := targetProblems[code]; ok {
		return p.kind, p.msg
	}
	return Unavailable, "the backup target could not be used; the server log has the details"
}

// backupFailure turns an error of using a target into one for people. The
// error text only goes to the server log, without the target's secrets.
func backupFailure(err error, c target.Config, keys ...string) *Error {
	code := backupCode(err)
	logTargetError("could not use a backup target", code, err.Error(), c, keys...)
	kind, msg := targetProblem(code)
	if _, known := targetProblems[code]; !known {
		code = codeUnknown
	}
	// "problem" tells the web which of targetProblems it is, to word it.
	return &Error{Kind: kind, Msg: msg, Code: CodeBackupTarget, Params: map[string]string{"problem": code}}
}

// logTargetError writes the technical text of a problem with a target to
// the server log, without the target's secrets.
func logTargetError(what, code, text string, c target.Config, keys ...string) {
	slog.Warn(what, "target", c.String(), "code", code, "err", scrubBackupError(text, c, keys...))
}

// backupRunMessage is what people are told about a run: nothing for a run
// without problems, else targetProblem of its code.
func backupRunMessage(code, cause string) string {
	switch code {
	case "":
		return ""
	case codeUnknown:
		return "the backup failed; the server log has the details"
	case codePruneFailed:
		if _, known := targetProblems[cause]; !known {
			return "the backup worked, but old backups could not be removed; the server log has the details"
		}
		_, msg := targetProblem(cause)
		return "the backup worked, but old backups could not be removed: " + msg
	}
	_, msg := targetProblem(code)
	return msg
}
