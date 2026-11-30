package control

import (
	"context"
	"errors"
	"strings"

	"github.com/danielgtmn/ownmail/internal/mail/config"
	"github.com/danielgtmn/ownmail/internal/mailsetup"
	"github.com/danielgtmn/ownmail/internal/store"
)

// Automatic setup of mail programs. Mail programs find their settings by
// themselves:
//
//   - Thunderbird (and others) at https://autoconfig.<domain>/mail/config-v1.1.xml
//     and https://<domain>/.well-known/autoconfig/mail/config-v1.1.xml;
//   - Outlook by POST to https://autodiscover.<domain>/autodiscover/autodiscover.xml;
//   - Apple devices from a profile the owner downloads for a mailbox.
//
// The public answers exist only for active mail domains and say nothing a
// DNS lookup would not (the mail host and the ports); never whether a
// mailbox exists. The reverse proxy in front of OwnMail passes the names
// autoconfig.<domain> and autodiscover.<domain> on to it like the mail host.

// Names below a mail domain that mail programs look up.
const (
	autoconfigLabel   = "autoconfig"
	autodiscoverLabel = "autodiscover"
)

// MailClientSetup is what a mail program needs to set itself up for an
// address of Domain.
type MailClientSetup struct {
	Domain string             `json:"domain"`
	Client MailClientSettings `json:"client"`
}

// clientSettings are the settings for programs; calendars and contacts
// only when the mail host serves them.
func (s *Service) clientSettings(host string) MailClientSettings {
	c := mailsetup.Settings(host)
	if host == s.MailHost() && s.selfServiceProblem() == "" {
		c = c.WithDAV()
	}
	return c
}

// errNoMailSetup is the answer of the public setup for everything that is
// not an active mail domain here.
var errNoMailSetup = errorf(NotFound, "no settings for mail programs here")

// MailSetupFor returns the settings for mail programs of an active mail
// domain. It needs no sign-in: mail programs ask before they have a
// password. Everything else (unknown or inactive domains, no mail host)
// answers NotFound alike, and nothing depends on a mailbox.
func (s *Service) MailSetupFor(ctx context.Context, domain string) (MailClientSetup, error) {
	d := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	host := s.MailHost()
	if host == "" || d == host || !config.ValidDomain(d) {
		return MailClientSetup{}, errNoMailSetup
	}
	md, err := s.store.MailDomain(ctx, d)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !md.Active) {
		return MailClientSetup{}, errNoMailSetup
	}
	if err != nil {
		return MailClientSetup{}, storeError(err)
	}
	return MailClientSetup{Domain: md.Domain, Client: s.clientSettings(host)}, nil
}

// MailboxSetup is what a mail program needs for one mailbox.
type MailboxSetup struct {
	Address string             `json:"address"`
	Client  MailClientSettings `json:"client"`
}

// MailboxSetupOf returns the settings for mail programs of a mailbox
// (whoever may see the mailbox; no password, nothing secret).
func (s *Service) MailboxSetupOf(ctx context.Context, a Actor, id string) (MailboxSetup, error) {
	m, err := s.visibleMailbox(ctx, a, id)
	if err != nil {
		return MailboxSetup{}, err
	}
	host, err := s.mailHostOrConflict()
	if err != nil {
		return MailboxSetup{}, err
	}
	return MailboxSetup{Address: m.LocalPart + "@" + m.Domain, Client: s.clientSettings(host)}, nil
}
