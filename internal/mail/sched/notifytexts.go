package sched

import (
	"time"

	"github.com/ownlabs-dev/ownmail/internal/lang"
)

var germanWeekdays = [...]string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}

// when is the start of an event for the reader: "Monday, 2 January 2006,
// 15:04 MST" ("Montag, 2. Januar 2006, 15:04 MST"); without the time for
// an event of whole days.
func when(t lang.Tag, start time.Time, date bool) string {
	if t == lang.German {
		s := germanWeekdays[start.Weekday()] + ", " + lang.German.Date(time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC))
		if !date {
			s += start.Format(", 15:04 MST")
		}
		return s
	}
	if date {
		return start.Format("Monday, 2 January 2006")
	}
	return start.Format("Monday, 2 January 2006, 15:04 MST")
}

// noticeTexts are the texts of the notification mails (NotificationMail).
var noticeTexts = lang.Catalog{
	"subject_invited":   {lang.English: "Invitation: {summary}", lang.German: "Einladung: {summary}"},
	"subject_changed":   {lang.English: "Updated invitation: {summary}", lang.German: "Geänderte Einladung: {summary}"},
	"subject_cancelled": {lang.English: "Cancelled: {summary}", lang.German: "Abgesagt: {summary}"},
	"subject_approval":  {lang.English: "Booking request for {resource}: {summary}", lang.German: "Buchungsanfrage für {resource}: {summary}"},
	"invited":           {lang.English: "{who} invited you to \"{summary}\".\n", lang.German: "{who} hat dich zu „{summary}“ eingeladen.\n"},
	"changed":           {lang.English: "{who} has changed \"{summary}\".\n", lang.German: "{who} hat „{summary}“ geändert.\n"},
	"cancelled":         {lang.English: "{who} has cancelled \"{summary}\".\n", lang.German: "{who} hat „{summary}“ abgesagt.\n"},
	"approval":          {lang.English: "{who} asks to book {resource} for \"{summary}\".\n", lang.German: "{who} möchte {resource} für „{summary}“ buchen.\n"},
	"when":              {lang.English: "\nWhen: {when}\n", lang.German: "\nWann: {when}\n"},
	"where":             {lang.English: "Where: {where}\n", lang.German: "Wo: {where}\n"},
	"cancelled_end": {
		lang.English: "\nYour calendar shows the event as cancelled. You can delete it there.\n",
		lang.German:  "\nDein Kalender zeigt den Termin als abgesagt. Du kannst ihn dort löschen.\n",
	},
	"approval_end": {
		lang.English: "\nThe booking waits for approval. Open the calendar of {resource} and accept or decline it there.\n",
		lang.German:  "\nDie Buchung wartet auf Freigabe. Öffne den Kalender von {resource} und nimm sie dort an oder lehne sie ab.\n",
	},
	"invited_end": {
		lang.English: "\nThe event is in your calendar already. Answer there.\n",
		lang.German:  "\nDer Termin steht schon in deinem Kalender. Antworte dort.\n",
	},
	"last": {
		lang.English: "\nThis is the last message about events from {who} for a while: further changes only show in your calendar.\n",
		lang.German:  "\nDas ist für eine Weile die letzte Nachricht über Termine von {who}: Weitere Änderungen siehst du nur in deinem Kalender.\n",
	},
	"turn_off": {
		lang.English: "\nYou can turn off these messages in your account, under \"Calendars and contacts\".\n",
		lang.German:  "\nDu kannst diese Nachrichten in deinem Konto unter „Kalender und Kontakte“ ausschalten.\n",
	},
}
