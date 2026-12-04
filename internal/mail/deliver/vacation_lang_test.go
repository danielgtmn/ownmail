package deliver

import (
	"testing"

	"github.com/ownlabs-dev/ownmail/internal/lang"
)

// TestVacationSubjectInTheLanguage: without a subject of their own, the
// reply's subject is in the language the person chose.
func TestVacationSubjectInTheLanguage(t *testing.T) {
	if err := vacationTexts.Check(); err != nil {
		t.Fatal(err)
	}
	if s := vacationTexts.Text(lang.German, "subject", "subject", "Hallo"); s != "Automatische Antwort: Hallo" {
		t.Errorf("German %q", s)
	}
	if s := vacationTexts.Text(lang.English, "subject", "subject", "Hi"); s != "Auto: Hi" {
		t.Errorf("English %q", s)
	}
}
