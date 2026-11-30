package control

import (
	"net"
	"net/http"
	"strings"
)

// The mail host is the web address of the people who read mail: the mail
// service's web handler serves their self-service API, calendars and
// contacts, the MCP endpoint and its OAuth server there (cmd/ownmail mounts
// it on the main HTTP listener).

// Why mailbox users have no sign-in page of their own on the mail host
// ("" when they have one, or will once the certificate is there).
const selfServiceNoHost = "no mail host"

func (s *Service) selfServiceProblem() string {
	if s.MailHost() == "" {
		return selfServiceNoHost
	}
	return ""
}

// requestHost is the request's Host without port and trailing dot, in
// lower case.
func requestHost(r *http.Request) string {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.TrimSuffix(strings.ToLower(host), ".")
}
