// Package qrcode draws text as a QR code for the web interfaces: the
// otpauth link of two-factor sign-in, which authenticator apps scan.
package qrcode

import (
	"fmt"
	"strings"

	"rsc.io/qr"
)

// Rows draws text as a QR code, one string per row, "1" for a dark module.
func Rows(text string) ([]string, error) {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, fmt.Errorf("QR code: %w", err)
	}
	rows := make([]string, c.Size)
	var b strings.Builder
	for y := range c.Size {
		b.Reset()
		for x := range c.Size {
			if c.Black(x, y) {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
		rows[y] = b.String()
	}
	return rows, nil
}
