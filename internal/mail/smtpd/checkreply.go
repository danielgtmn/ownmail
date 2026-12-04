package smtpd

import (
	"context"
	"io"
	"net/mail"
	"os"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/checkreply"
	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// storeCheckReply keeps the answer of a checking service in the spooled
// message f, sent to the check address to (#20). Anyone may send to such
// an address; the panel only shows the answer whose token it sent itself.
// A message without text is accepted and dropped, like a report that is
// none; only failing to store is answered, with a temporary error.
func (ss *session) storeCheckReply(ctx context.Context, f *os.File, to string) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return errLocal
	}
	checks, text, err := checkreply.FromMessage(f)
	if err != nil {
		ss.s.log.Info("smtp: an answer to a deliverability check held no text", "remote", ss.remote, "err", err)
		return nil
	}
	local, domain, _ := config.SplitAddress(to)
	from := ss.from
	if _, err := f.Seek(0, io.SeekStart); err == nil {
		if m, err := mail.ReadMessage(io.LimitReader(f, 64<<10)); err == nil {
			if a, err := mail.ParseAddress(m.Header.Get("From")); err == nil {
				from = a.Address
			}
		}
	}
	if checks == nil {
		checks = []config.CheckResult{}
	}
	r := config.CheckReply{Token: config.CheckToken(local), Domain: domain, Received: time.Now().UTC(),
		From: from, Checks: checks, Text: text}
	if err := ss.s.opts.Store.AddCheckReply(ctx, r); err != nil {
		ss.s.log.Error("smtp: storing the answer to a deliverability check", "err", err)
		return errLocal
	}
	ss.s.log.Info("smtp: answer to a deliverability check received", "remote", ss.remote, "domain", domain, "results", len(checks))
	return nil
}
