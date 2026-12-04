package control

import (
	"flag"
	"testing"

	"github.com/ownlabs-dev/ownmail/internal/textcode"
)

var updateTexts = flag.Bool("update-texts", false, "rewrite the web's lists of server texts")

// TestServerTexts keeps the web's list of error codes current: every code
// with its English text, so the web can check its catalogs word each one
// with the same values (web/src/shared/servertexts).
func TestServerTexts(t *testing.T) {
	texts, err := textcode.Collect(".", textcode.Call{Func: "coded", Code: 1, Text: 2})
	if err != nil {
		t.Fatal(err)
	}
	for code, p := range targetProblems {
		texts[CodeBackupTarget+"."+code] = p.msg
	}
	_, texts[CodeBackupTarget+"."+codeUnknown] = targetProblem(codeUnknown)
	if err := textcode.Sync("../../web/src/shared/servertexts/api.json", texts, *updateTexts); err != nil {
		t.Fatal(err)
	}
	// The notes on DNS records and the details of health checks.
	notes, err := textcode.Collect(".", textcode.Call{Func: "say", Code: 0, Text: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := textcode.Sync("../../web/src/shared/servertexts/notes.json", notes, *updateTexts); err != nil {
		t.Fatal(err)
	}
}

func TestCodedFillsValues(t *testing.T) {
	e := coded(Invalid, "domain_invalid", `"{domain}" is not valid; like mail.{domain}`, "domain", "x")
	if e.Msg != `"x" is not valid; like mail.x` || e.Code != "domain_invalid" || e.Params["domain"] != "x" {
		t.Fatalf("got %+v", e)
	}
	if e := coded(Conflict, "a", "text"); e.Params != nil {
		t.Fatalf("params without values: %v", e.Params)
	}
}
