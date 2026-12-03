package control

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/depot/s3"

	"github.com/ownlabs-dev/ownmail/internal/backup"
	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	"github.com/ownlabs-dev/ownmail/internal/backup/target"
)

func TestBackupCode(t *testing.T) {
	// A port nobody listens on: a real refused connection.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	_, dialErr := net.DialTimeout("tcp", addr, time.Second)
	if dialErr == nil {
		t.Skip("the closed port answered")
	}

	for _, tc := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("sftp: connect: %w", dialErr), codeUnreachable},
		{fmt.Errorf("sftp: connect: %w", &net.DNSError{Err: "no such host", Name: "nowhere.invalid", IsNotFound: true}), codeUnreachable},
		{errors.New("sftp: connect: dial tcp: lookup nowhere.invalid: no such host"), codeUnreachable},
		{fmt.Errorf("sftp: connect: %w", context.DeadlineExceeded), codeTimeout},
		{errors.New("sftp: ssh: handshake failed: ssh: unable to authenticate, attempted methods [none password], no supported methods remain"), codeSignIn},
		{errors.New("sftp: ssh: handshake failed: sftp: host key ssh-ed25519 SHA256:abc is not one of the configured HostKeys"), codeHostKey},
		{errors.New(`sftp: root "backups": sftp: no such file`), codeFolder},
		{errors.New(`sftp: permission denied ("denied")`), codeDenied},
		{errors.New("sftp: connection lost: EOF"), codeConnLost},
		{fmt.Errorf("put: %w", &s3.Error{StatusCode: 404, Code: "NoSuchBucket"}), codeBucket},
		{&s3.Error{StatusCode: 403, Code: "InvalidAccessKeyId"}, codeSignIn},
		{&s3.Error{StatusCode: 403, Code: "SignatureDoesNotMatch"}, codeSignIn},
		{&s3.Error{StatusCode: 403, Code: "AccessDenied"}, codeDenied},
		{&s3.Error{StatusCode: 500}, codeRefused},
		{fmt.Errorf("open: %w", repo.ErrWrongKey), codeWrongKey},
		{fmt.Errorf("open: %w", repo.ErrFormat), codeDamaged},
		{fmt.Errorf("restore: %w", repo.ErrNothingSelected), codeNotFound},
		{repo.ErrSnapshotNotFound, codeNotFound},
		{fmt.Errorf("x: %w", backup.ErrNoMailboxData), codeNoMail},
		{fmt.Errorf("%w (3 MB left)", backup.ErrServerFull), codeServerFull},
		{backup.ErrMailboxTooLarge, codeTooLarge},
		{fmt.Errorf("wrapped: %w", withCode(codeOtherBackups, errors.New("x"))), codeOtherBackups},
		{errors.New("something else"), ""},
	} {
		if got := backupCode(tc.err); got != tc.want {
			t.Errorf("%v: code %q, want %q", tc.err, got, tc.want)
		}
	}
}

// Error text keeps no secrets, control characters or great lengths.
func TestScrubBackupError(t *testing.T) {
	c := target.Config{Kind: target.SFTP, Password: "pw-" + newRunID(), PrivateKeyPassphrase: "pp-" + newRunID()}
	key := repo.NewRecoveryKey().Reveal()
	got := scrubBackupError("a "+c.Password+" b "+c.PrivateKeyPassphrase+" c "+key+"\x1b[31m"+strings.Repeat("x", 2000), c, key)
	if strings.Contains(got, c.Password) || strings.Contains(got, c.PrivateKeyPassphrase) || strings.Contains(got, key) ||
		strings.Contains(got, "\x1b") || len(got) > maxBackupErrorLen+4 {
		t.Fatalf("%q", got)
	}
	if msg := backupRunMessage(codePruneFailed, codeLocked); !strings.Contains(msg, "old backups could not be removed") {
		t.Fatalf("%q", msg)
	}
	if msg := backupRunMessage(codeUnknown, ""); !strings.Contains(msg, "server log") {
		t.Fatalf("%q", msg)
	}
}
