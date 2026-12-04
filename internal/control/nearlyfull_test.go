package control

import (
	"testing"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// TestMailboxViewNearlyFull: the administration sees a mailbox as nearly
// full from 90 % of its quota, never without a quota.
func TestMailboxViewNearlyFull(t *testing.T) {
	usage := map[string]config.MailboxStatus{"s1": {StorageID: "s1", UsedBytes: 900}}
	for _, c := range []struct {
		quota int64
		want  bool
	}{{1000, true}, {1001, false}, {0, false}} {
		v := mailboxView(store.Mailbox{StorageID: "s1", LocalPart: "a", Domain: "example.org", QuotaBytes: c.quota}, usage)
		if v.Usage == nil || v.Usage.NearlyFull != c.want {
			t.Errorf("quota %d: usage %+v, want nearly full %v", c.quota, v.Usage, c.want)
		}
	}
	if v := mailboxView(store.Mailbox{StorageID: "s1", QuotaBytes: 1000}, nil); v.Usage != nil {
		t.Errorf("usage without the mail service: %+v", v.Usage)
	}
}
