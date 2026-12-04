// Package textcode words texts the server sends with a stable code and
// named values, so that a program (the web interface) can put them into
// the person's language, while everything else keeps reading the English
// text.
//
// A text is written once, in English, with its values as {name}:
//
//	msg, params := textcode.Fill("{domain} is not a valid domain name", "domain", d)
//
// The web holds a sentence for each code in its catalogs; a test in each
// package that sends codes writes the English texts to
// web/src/shared/servertexts/*.json (see Collect), so the web can check it
// knows every code with the same values.
package textcode

import "strings"

// Fill puts the values of params (name, value, name, value, …) into text
// and returns the text and the values by name (nil without any).
func Fill(text string, params ...string) (string, map[string]string) {
	if len(params) == 0 {
		return text, nil
	}
	m := make(map[string]string, len(params)/2)
	pairs := make([]string, 0, len(params))
	for i := 0; i+1 < len(params); i += 2 {
		m[params[i]] = params[i+1]
		pairs = append(pairs, "{"+params[i]+"}", params[i+1])
	}
	return strings.NewReplacer(pairs...).Replace(text), m
}
