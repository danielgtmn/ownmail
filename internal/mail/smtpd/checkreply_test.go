package smtpd

import (
	"context"
	"strings"
	"testing"
)

const checkToken = "0123456789abcdef0123456789abcdef"

func checkAnswer(to string) string {
	return "From: Verifier <check-auth@verifier.test>\r\nTo: " + to + "\r\nSubject: Authentication Report\r\n\r\n" +
		"Summary of Results\r\nSPF check:          pass\r\nDKIM check:         pass\r\nDMARC check:        fail\r\n"
}

func TestCheckReplyReceived(t *testing.T) {
	t.Parallel()
	e := start(t, testConfig(t))
	ctx := context.Background()
	to := "ownmail-check-" + checkToken + "@example.org"

	c := dial(t, e.addr, false)
	if err := send(c, "", []string{to}, checkAnswer(to)); err != nil {
		t.Fatal(err)
	}
	list, err := e.store.CheckReplies(ctx, "example.org")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Token != checkToken || list[0].From != "check-auth@verifier.test" || len(list[0].Checks) != 3 ||
		list[0].Checks[2].Name != "dmarc" || list[0].Checks[2].Result != "fail" || !strings.Contains(list[0].Text, "Summary") {
		t.Fatalf("answers: %+v", list)
	}
	if len(inbox(t, e, idAlice)) != 0 || len(inbox(t, e, idBob)) != 0 {
		t.Fatal("an answer was delivered to a mailbox")
	}
	// Together with a mailbox: both get it.
	if err := send(c, "check-auth@verifier.test", []string{to, "alice@example.org"}, checkAnswer(to)); err != nil {
		t.Fatal(err)
	}
	if len(inbox(t, e, idAlice)) != 1 {
		t.Fatal("alice did not get her copy")
	}
	// Only addresses of exactly that form, only at mail domains.
	c.Reset()
	c.Mail("x@sender.test", nil)
	for _, rcpt := range []string{"ownmail-check-0123@example.org", "ownmail-check-" + strings.ToUpper(checkToken[:4]) + checkToken[4:] + "x@example.org",
		"ownmail-check-" + checkToken + "@mail.example.net", "ownmail-check-" + checkToken + "@other.test"} {
		if got := code(c.Rcpt(rcpt, nil)); got < 500 {
			t.Errorf("%s accepted: %d", rcpt, got)
		}
	}
}
