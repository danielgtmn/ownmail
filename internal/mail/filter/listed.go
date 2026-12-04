package filter

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// SenderZones are the blocklists the server's own addresses are looked up
// in (the deliverability check, #20): the Spamhaus zones among the
// configured ones (zen.spamhaus.org without any; a DQS zone answers
// queries a public resolver would get refused) and config.SenderBlocklists.
func SenderZones(configured []string) []string {
	var out []string
	for _, z := range configured {
		if isSpamhaus(z) {
			out = append(out, z)
		}
	}
	if len(out) == 0 {
		out = append(out, "zen.spamhaus.org")
	}
	for _, z := range config.SenderBlocklists {
		if !slices.Contains(out, z) {
			out = append(out, z)
		}
	}
	return out
}

// ipv6Zone tells whether a zone lists IPv6 addresses too.
func ipv6Zone(zone string) bool { return isSpamhaus(zone) }

// reverseName is ip in the form of a blocklist query: reversed octets for
// IPv4, reversed nibbles for IPv6.
func reverseName(ip netip.Addr) string {
	if ip.Is4() {
		b := ip.As4()
		return fmt.Sprintf("%d.%d.%d.%d", b[3], b[2], b[1], b[0])
	}
	b := ip.As16()
	var sb strings.Builder
	for i := len(b) - 1; i >= 0; i-- {
		fmt.Fprintf(&sb, "%x.%x.", b[i]&0xf, b[i]>>4)
	}
	return strings.TrimSuffix(sb.String(), ".")
}

// Listed looks the addresses up in the zones, all at once. A listing is
// any answer in 127.0.0.0/8 outside 127.255.255.0/24 (which means the list
// refused the query).
func (f *Filter) Listed(ctx context.Context, ips []netip.Addr, zones []string) []config.ListedResult {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	type job struct {
		ip   netip.Addr
		zone string
	}
	var jobs []job
	for _, ip := range ips {
		for _, z := range zones {
			jobs = append(jobs, job{ip.Unmap(), z})
		}
	}
	out := make([]config.ListedResult, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		out[i] = config.ListedResult{Address: j.ip.String(), Zone: config.MaskZone(j.zone)}
		if j.ip.Is6() && !ipv6Zone(j.zone) {
			out[i].State = config.ListedSkipped
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			answers, err := f.opts.Resolver.LookupIPAddr(ctx, reverseName(j.ip)+"."+j.zone)
			out[i].State = listedState(answers, err, &out[i].Codes)
		}()
	}
	wg.Wait()
	return out
}

func listedState(answers []net.IPAddr, err error, codes *[]string) string {
	if err != nil {
		if de, ok := err.(*net.DNSError); ok && de.IsNotFound {
			return config.ListedNo
		}
		return config.ListedUnknown
	}
	refused := false
	for _, a := range answers {
		v4 := a.IP.To4()
		if v4 == nil || v4[0] != 127 {
			continue
		}
		if v4[1] == 255 && v4[2] == 255 {
			refused = true
			continue
		}
		*codes = append(*codes, v4.String())
	}
	switch {
	case len(*codes) > 0:
		return config.ListedYes
	case refused:
		return config.ListedRefused
	}
	return config.ListedNo
}
