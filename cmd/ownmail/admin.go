package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ownlabs-dev/ownmail/internal/control"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// runAdmin is local recovery on the server's command line: whoever can run
// it can read the data directory anyway.
func runAdmin(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] != "reset-password" {
		fmt.Fprint(stderr, usage)
		return errors.New("unknown admin command; use: ownmail admin reset-password <email>")
	}
	fs := flag.NewFlagSet("admin reset-password", flag.ContinueOnError)
	fs.SetOutput(stderr)
	data := fs.String("data", "/data", "data directory")
	if err := parseFlags(fs, args[1:], os.LookupEnv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: ownmail admin reset-password [-data DIR] <email>")
	}
	file := filepath.Join(*data, dbFile)
	if _, err := os.Stat(file); err != nil {
		return fmt.Errorf("no OwnMail data in %s: %w", *data, err)
	}
	st, err := store.Open(file)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	// Only the store is needed: nothing is pushed to the mail service.
	svc, err := control.New(ctx, control.Config{Store: st, TLSMode: control.TLSInternal})
	if err != nil {
		return err
	}
	pw := control.NewPassword()
	if err := svc.ResetAdminPassword(ctx, fs.Arg(0), pw); err != nil {
		if control.KindOf(err) == control.NotFound {
			return fmt.Errorf("there is no admin with the address %s", fs.Arg(0))
		}
		return err
	}
	fmt.Fprintf(stdout, "New password for %s (shown only now; every session of the admin has ended and two-factor sign-in is off):\n%s\n", store.NormalizeEmail(fs.Arg(0)), pw)
	return nil
}
