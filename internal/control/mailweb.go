package control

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
