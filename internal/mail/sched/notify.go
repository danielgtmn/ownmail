package sched

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"time"

	"github.com/emersion/go-ical"

	"github.com/ownlabs-dev/ownmail/internal/lang"
	"github.com/ownlabs-dev/ownmail/internal/mail/davobj"
)

// Notification mail (G5b-1b): when an invitation, a change that
// reschedules or a cancellation from inside the organisation reaches a
// person's calendar, they get a short plain mail about it, unless they
// turned it off. It has no calendar part on purpose: mail programs would
// offer to accept it and write a second copy of the event. It is
// delivered locally, marked Auto-Submitted, and counts against no limit.

// Limits of notification mail: per organiser and recipient mailbox at most
// MaxNoticeMailsPerHour an hour and MaxNoticeMailsPerDay a day, per
// organiser MaxNoticeMailsPerOrganiser an hour (an organiser cannot get
// around the per-event limit of changes by spreading them over many
// events). Beyond them only the notice in the scheduling inbox is written.
const (
	MaxNoticeMailsPerHour      = 10
	MaxNoticeMailsPerDay       = 50
	MaxNoticeMailsPerOrganiser = 500
)

// KeyNoticeMails + organiser storage id (+ ":" + recipient storage id):
// one send log entry per notification mail.
const KeyNoticeMails = "schednotice:"

// Kinds of notices.
const (
	NoticeInvited   = "invited"
	NoticeChanged   = "changed"
	NoticeCancelled = "cancelled"
	// NoticeApproval: a booking of a room or equipment waits for the
	// reader, who has Write on it, to accept or decline it (G5b-2).
	NoticeApproval = "approval"
)

// Notice is what a notification mail says.
type Notice struct {
	Kind string
	// FromName and From are the organiser (display name and address).
	FromName, From string
	// To is the attendee's address.
	To string
	// Cal is the event as the attendee's copy shows it.
	Cal *ical.Calendar
	// Host names the server (Message-ID).
	Host string
	// Sender is the address of someone who changed the organiser's
	// calendar for them (a holder of a team calendar), "" for the organiser.
	Sender string
	// Last: the limit of these mails is reached; further changes only show
	// in the calendar for a while.
	Last bool
	// Resource names the room or equipment of a NoticeApproval.
	Resource string
	// Lang is the language of the reader (storage.Store.Language).
	Lang lang.Tag
}

// NotificationMail builds the notification mail of n.
func NotificationMail(n Notice, now time.Time) []byte {
	var b bytes.Buffer
	from := mail.Address{Name: oneLine(n.FromName, 100), Address: n.From}
	fmt.Fprintf(&b, "From: %s\r\n", from.String())
	if n.Sender != "" && n.Sender != n.From {
		fmt.Fprintf(&b, "Sender: %s\r\n", (&mail.Address{Address: n.Sender}).String())
	}
	fmt.Fprintf(&b, "To: %s\r\n", (&mail.Address{Address: n.To}).String())
	sum := summary(n.Cal)
	t := n.Lang
	subj := noticeTexts.Text(t, "subject_invited", "summary", sum)
	switch n.Kind {
	case NoticeChanged:
		subj = noticeTexts.Text(t, "subject_changed", "summary", sum)
	case NoticeCancelled:
		subj = noticeTexts.Text(t, "subject_cancelled", "summary", sum)
	case NoticeApproval:
		subj = noticeTexts.Text(t, "subject_approval", "resource", oneLine(n.Resource, 100), "summary", sum)
	}
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subj))
	fmt.Fprintf(&b, "Date: %s\r\n", now.Format(time.RFC1123Z))
	id := make([]byte, 16)
	rand.Read(id)
	host := n.Host
	if host == "" {
		host = "localhost"
	}
	fmt.Fprintf(&b, "Message-ID: <%s@%s>\r\n", hex.EncodeToString(id), host)
	b.WriteString("Auto-Submitted: auto-generated\r\n")
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
	qp := quotedprintable.NewWriter(&b)
	qp.Write([]byte(strings.ReplaceAll(noticeText(n), "\n", "\r\n")))
	qp.Close()
	b.WriteString("\r\n")
	return b.Bytes()
}

func noticeText(n Notice) string {
	var b strings.Builder
	who := oneLine(n.FromName, 100)
	if who == "" {
		who = n.From
	}
	sum := summary(n.Cal)
	t := n.Lang
	text := func(key string, params ...string) { b.WriteString(noticeTexts.Text(t, key, params...)) }
	switch n.Kind {
	case NoticeChanged:
		text("changed", "who", who, "summary", sum)
	case NoticeCancelled:
		text("cancelled", "who", who, "summary", sum)
	case NoticeApproval:
		text("approval", "who", who, "resource", oneLine(n.Resource, 100), "summary", sum)
	default:
		text("invited", "who", who, "summary", sum)
	}
	if m := master(n.Cal); m != nil {
		if start, date, ok := davobj.StartOf(n.Cal, m); ok {
			text("when", "when", when(t, start, date))
		}
		if p := m.Props.Get(ical.PropLocation); p != nil {
			if l, err := p.Text(); err == nil && oneLine(l, 200) != "" {
				text("where", "where", oneLine(l, 200))
			}
		}
	}
	switch n.Kind {
	case NoticeCancelled:
		text("cancelled_end")
	case NoticeApproval:
		text("approval_end", "resource", oneLine(n.Resource, 100))
	default:
		text("invited_end")
	}
	if n.Last {
		text("last", "who", who)
	}
	text("turn_off")
	return b.String()
}
