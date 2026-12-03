package server

import (
	"crypto/ecdsa"
	"crypto/tls"
	"crypto/x509"
	"errors"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// certSet are the certificates of one configuration. The mail host's
// (certs) are presented whatever the SNI: clients without SNI and clients
// asking for another name get them. A domain's own name for mail programs
// has its own certificates (other), presented when the SNI asks for a name
// they are valid for.
type certSet struct {
	certs []tls.Certificate // in config order, Leaf set
	other []tls.Certificate
}

func parseCertList(cs []config.Certificate) ([]tls.Certificate, error) {
	var out []tls.Certificate
	for _, c := range cs {
		kp, err := tls.X509KeyPair([]byte(c.CertPEM), []byte(c.KeyPEM))
		if err != nil {
			return nil, err
		}
		if kp.Leaf == nil {
			if kp.Leaf, err = x509.ParseCertificate(kp.Certificate[0]); err != nil {
				return nil, err
			}
		}
		out = append(out, kp)
	}
	return out, nil
}

func parseCerts(cs, other []config.Certificate) (*certSet, error) {
	certs, err := parseCertList(cs)
	if err != nil {
		return nil, err
	}
	o, err := parseCertList(other)
	if err != nil {
		return nil, err
	}
	return &certSet{certs: certs, other: o}, nil
}

// pick chooses a certificate for a handshake: one for the asked name among
// the other certificates, else one of the mail host's. Of those, ECDSA when
// the client supports it, otherwise the first one it supports (RSA for old
// servers), otherwise the first one.
func (s *certSet) pick(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	if s == nil || len(s.certs) == 0 {
		return nil, errors.New("no certificate")
	}
	list := s.certs
	if name := hello.ServerName; name != "" {
		var own []tls.Certificate
		for i := range s.other {
			if s.other[i].Leaf.VerifyHostname(name) == nil {
				own = append(own, s.other[i])
			}
		}
		if len(own) > 0 {
			list = own
		}
	}
	// SupportsCertificate also checks the name; the list is for the name
	// already (or the mail host's, given whatever the name), so only key
	// type and signature algorithms matter.
	h := *hello
	h.ServerName = ""
	hello = &h
	for i := range list {
		if _, ok := list[i].PrivateKey.(*ecdsa.PrivateKey); ok && hello.SupportsCertificate(&list[i]) == nil {
			return &list[i], nil
		}
	}
	for i := range list {
		if hello.SupportsCertificate(&list[i]) == nil {
			return &list[i], nil
		}
	}
	return &list[0], nil
}
