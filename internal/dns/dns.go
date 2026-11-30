// Package dns looks up DNS records: at a domain's authoritative
// nameservers (Authoritative), which see a new record at once, and with
// small helpers to check where a name points. OwnMail only reads DNS; it
// never changes records. People enter them at their DNS provider.
package dns
