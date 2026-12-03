package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ownlabs-dev/ownmail/internal/backup"
)

// runBackup writes an archive of the data directory (`ownmail backup`):
// a consistent copy of the database, secret.key, the mail data and the
// certificates, as a tar.gz that `tar -xzf` unpacks into a data directory.
// It is safe while `ownmail serve` runs.
func runBackup(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	fs.SetOutput(stderr)
	data := fs.String("data", "/data", "data directory")
	out := fs.String("out", "", "the archive to write (a new file, mode 0600)")
	noMail := fs.Bool("no-mail", false, "leave the mail data out")
	if err := parseFlags(fs, args, lookupDataOnly); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("backup: unexpected argument %q", fs.Arg(0))
	}
	if *out == "" {
		return errors.New("backup needs -out, the file to write")
	}
	if _, err := os.Stat(filepath.Join(*data, backup.DBFile)); err != nil {
		return fmt.Errorf("no OwnMail data in %s: %w", *data, err)
	}
	if err := backup.Create(*data, *out, backup.Sources{NoMail: *noMail, FromDatabase: true}); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	fmt.Fprintf(stderr, "Wrote %s. It holds the secret key and every mailbox: keep it as safe as the server.\n", *out)
	return nil
}

// lookupDataOnly takes only -data from the environment (OWNMAIL_DATA, as
// serve does): the other flags of the backup commands have no variables.
func lookupDataOnly(name string) (string, bool) {
	if name != envName("data") {
		return "", false
	}
	return os.LookupEnv(name)
}
