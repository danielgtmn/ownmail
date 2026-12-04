package dav

import (
	"bytes"
	"errors"
	"testing"
)

// FuzzParseXML reads request bodies as a signed-in CalDAV or CardDAV
// client can send them. The tree it returns stays within the depth and
// element limits, and its namespace declarations are dropped.
func FuzzParseXML(f *testing.F) {
	for _, s := range []string{
		`<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:displayname/><d:resourcetype/></d:prop></d:propfind>`,
		`<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:prop><c:calendar-user-type/></d:prop></d:propfind>`,
		`<c:calendar-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:prop><d:getetag/></d:prop>` +
			`<c:filter><c:comp-filter name="VCALENDAR"><c:comp-filter name="VEVENT"><c:time-range start="20240101T000000Z" end="20250101T000000Z"/>` +
			`</c:comp-filter></c:comp-filter></c:filter></c:calendar-query>`,
		`<card:addressbook-query xmlns:d="DAV:" xmlns:card="urn:ietf:params:xml:ns:carddav"><d:prop><card:address-data/></d:prop>` +
			`<card:filter test="anyof"><card:prop-filter name="EMAIL"><card:text-match collation="i;unicode-casemap" match-type="contains">a&amp;b</card:text-match></card:prop-filter></card:filter></card:addressbook-query>`,
		`<d:principal-property-search xmlns:d="DAV:"><d:property-search><d:prop><d:displayname/></d:prop><d:match>RESOURCE</d:match></d:property-search></d:principal-property-search>`,
		`<propertyupdate xmlns="DAV:"><set><prop><displayname><![CDATA[Home]]></displayname></prop></set></propertyupdate>`,
		`<!DOCTYPE x [<!ENTITY a "b">]><x>&a;</x>`,
		`<a/><b/>`,
		`<a><b></a>`,
		``,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		root, err := parseXML(bytes.NewReader(data))
		if err != nil {
			if root != nil || !(errors.Is(err, errBadXML) || errors.Is(err, errTooLarge)) {
				t.Fatalf("root %v, error %v", root, err)
			}
			return
		}
		nodes := 0
		var walk func(n *node, depth int)
		walk = func(n *node, depth int) {
			nodes++
			if depth > maxXMLDepth {
				t.Fatalf("depth %d", depth)
			}
			for _, a := range n.attr {
				if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
					t.Fatalf("namespace declaration kept: %v", a)
				}
			}
			for _, k := range n.kids {
				walk(k, depth+1)
			}
		}
		if root != nil {
			walk(root, 1)
		}
		if nodes > maxXMLNodes {
			t.Fatalf("%d elements", nodes)
		}
	})
}
