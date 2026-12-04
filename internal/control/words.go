package control

import (
	"slices"

	"github.com/ownlabs-dev/ownmail/internal/textcode"
)

// Words is one sentence (or a few) of a text people read, as a code with
// its values, so a program (the web) can put the text into the person's
// language; the English text is in the field beside it (note, detail). A
// text can have several parts, read one after the other.
type Words struct {
	Code   string            `json:"code"`
	Params map[string]string `json:"params,omitempty"`
}

// text is an English text and its words. say makes one; also joins two.
type text struct {
	en    string
	words []Words
}

// say is a text with a code: en is the English, with values as {name},
// params the names and values (name, value, …). TestServerTexts writes the
// texts to the web's list (web/src/shared/servertexts/notes.json).
func say(code, en string, params ...string) text {
	msg, m := textcode.Fill(en, params...)
	return text{en: msg, words: []Words{{Code: code, Params: m}}}
}

// also is t followed by o.
func (t text) also(o text) text {
	switch {
	case t.en == "":
		return o
	case o.en == "":
		return t
	}
	return text{en: t.en + " " + o.en, words: append(slices.Clone(t.words), o.words...)}
}

func (r *MailRecord) setNote(t text) { r.Note, r.NoteWords = t.en, t.words }

func (c *MailHealthCheck) setDetail(t text) { c.Detail, c.DetailWords = t.en, t.words }

func (c *MailHealthCheck) detail() text { return text{en: c.Detail, words: c.DetailWords} }
