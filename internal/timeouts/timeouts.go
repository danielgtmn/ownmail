// Package timeouts holds the time limits of OwnMail's HTTP server, so a
// slow or stalled client cannot hold a connection forever.
//
// OwnMail normally sits behind a reverse proxy, which has its own limits
// towards clients. These are the second line: they also apply when OwnMail
// is reached directly.
package timeouts

import (
	"net/http"
	"time"
)

const (
	// ReadHeader bounds reading the request headers.
	ReadHeader = 10 * time.Second
	// Read bounds reading a whole request, headers and body. JSON bodies
	// are at most 1 MB, calendar and contact uploads 16 MB, requests of AI
	// programs 32 MB; uploads of mail to import get Long instead.
	Read = 2 * time.Minute
	// Write bounds a request from the end of reading its headers until the
	// response is written, so it includes the work of the handler (DNS
	// lookups, provider calls).
	Write = 5 * time.Minute
	// Idle is how long a kept-alive connection may wait for the next
	// request. It is longer than the 2 minutes common reverse proxies keep
	// idle connections to their upstream, so the proxy, not OwnMail, closes
	// them: a connection closed by OwnMail while the proxy reuses it would
	// fail the request.
	Idle = 3 * time.Minute

	// LongRead bounds reading the body of a request that carries a part of
	// an upload or streams an export.
	LongRead = time.Hour
	// LongWrite leaves 10 minutes after LongRead to answer.
	LongWrite = LongRead + 10*time.Minute
)

// Server returns an http.Server with the limits above.
func Server(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: ReadHeader,
		ReadTimeout:       Read,
		WriteTimeout:      Write,
		IdleTimeout:       Idle,
	}
}

// Long gives requests to h the longer limits for uploads, counted
// from the moment h is called.
func Long(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		Extend(w)
		h.ServeHTTP(w, r)
	})
}

// Extend applies LongRead and LongWrite to the request of w. It does
// nothing where the connection does not support deadlines (e.g. in tests).
func Extend(w http.ResponseWriter) {
	now := time.Now()
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(now.Add(LongRead))
	_ = rc.SetWriteDeadline(now.Add(LongWrite))
}
