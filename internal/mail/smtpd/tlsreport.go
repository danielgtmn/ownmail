package smtpd

import (
	"context"
	"io"
	"os"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/tlsrpt"
)

// storeTLSReport keeps the TLS report in the spooled message f, the parts
// about our own domains (anyone may send to the address, so reports about
// other domains are dropped). A message that is no report is accepted all
// the same and dropped: the sender cannot do anything about it, and a
// bounce would only go to an automated address. Only failing to store is
// answered, with a temporary error so the sender tries again.
func (ss *session) storeTLSReport(ctx context.Context, f *os.File) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return errLocal
	}
	list, err := tlsrpt.FromMessage(f, time.Now())
	if err != nil {
		ss.s.log.Info("smtp: a message to the TLS report address held no report", "remote", ss.remote, "err", err)
		return nil
	}
	ours := list[:0]
	for _, r := range list {
		if _, ok := ss.dir.Domain(r.Domain); ok {
			ours = append(ours, r)
		}
	}
	if len(ours) == 0 {
		ss.s.log.Info("smtp: a TLS report about none of our domains was dropped", "remote", ss.remote)
		return nil
	}
	if err := ss.s.opts.Store.AddTLSReports(ctx, ours); err != nil {
		ss.s.log.Error("smtp: storing a TLS report", "err", err)
		return errLocal
	}
	ss.s.log.Info("smtp: TLS report received", "remote", ss.remote, "org", ours[0].Org, "domain", ours[0].Domain)
	return nil
}
