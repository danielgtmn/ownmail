// Command ownmail is OwnMail, a self-hosted mail server: one process that
// runs the mail service (SMTP, submission, IMAP, ManageSieve, calendars and
// contacts) and its administration (web interface and API).
//
//	ownmail serve                         run the server
//	ownmail version                       print the version
//	ownmail admin reset-password <email>  set a new password for an admin
package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
)

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

const usage = `usage:
  ownmail serve [flags]                       run the mail server and its administration
  ownmail version                             print the version
  ownmail admin reset-password [-data DIR] <email>
                                              set a new password for an admin (printed once)

Run "ownmail serve -h" for the flags of serve. Every flag can also be set in
the environment as OWNMAIL_<NAME> (for example OWNMAIL_DATA=/data); a flag
on the command line wins.
`

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "ownmail:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return fmt.Errorf("no command given")
	}
	switch args[0] {
	case "serve":
		return runServe(args[1:])
	case "version", "-version", "--version":
		fmt.Fprintln(stdout, "ownmail", version)
		return nil
	case "admin":
		return runAdmin(args[1:], stdout, stderr)
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usage)
		return nil
	}
	fmt.Fprint(stderr, usage)
	return fmt.Errorf("unknown command %q", args[0])
}
