package account

import (
	"flag"
	"testing"

	"github.com/ownlabs-dev/ownmail/internal/mail/oauth"
	"github.com/ownlabs-dev/ownmail/internal/textcode"
)

var updateTexts = flag.Bool("update-texts", false, "rewrite the web's lists of server texts")

// TestServerTexts keeps the page's list of error codes current: every code
// with its English text, so the web can check its catalogs word each one
// with the same values (web/src/shared/servertexts).
func TestServerTexts(t *testing.T) {
	texts, err := textcode.Collect(".", textcode.Call{Func: "writeCoded", Code: 2, Text: 3})
	if err != nil {
		t.Fatal(err)
	}
	if err := textcode.Sync("../../../web/src/shared/servertexts/account.json", texts, *updateTexts); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		err  error
		text string
	}{
		{oauth.ErrRequestGone, msgRequestGone},
		{oauth.ErrNotAllowed, msgProgramsNotAllowed},
		{oauth.ErrTooMany, msgProgramsMax},
	} {
		if c.err.Error() != c.text {
			t.Errorf("the text of %q is written differently here: %q", c.err, c.text)
		}
	}
}
