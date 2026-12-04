package lang

import (
	"testing"
	"time"
)

func TestOf(t *testing.T) {
	for in, want := range map[string]Tag{"de": German, "de-AT": German, "DE_de": German, "en": English, "": English, "fr": English} {
		if got := Of(in); got != want {
			t.Errorf("Of(%q) = %s, want %s", in, got, want)
		}
	}
	if !Valid("de") || !Valid("en") || Valid("de-AT") || Valid("") {
		t.Error("Valid accepts only the tags themselves")
	}
}

func TestSizeAndDate(t *testing.T) {
	if s := German.Size(3 << 29); s != "1,5 GB" {
		t.Errorf("German size %q", s)
	}
	if s := English.Size(3 << 29); s != "1.5 GB" {
		t.Errorf("English size %q", s)
	}
	if s := German.Size(512 << 20); s != "512 MB" {
		t.Errorf("German size %q", s)
	}
	d := time.Date(2027, 3, 1, 23, 0, 0, 0, time.UTC)
	if s := German.Date(d); s != "1. März 2027" {
		t.Errorf("German date %q", s)
	}
	if s := English.Date(d); s != "1 March 2027" {
		t.Errorf("English date %q", s)
	}
}

func TestCatalog(t *testing.T) {
	c := Catalog{"hi": {English: "Hello {name}", German: "Hallo {name}"}}
	if err := c.Check(); err != nil {
		t.Fatal(err)
	}
	if s := c.Text(German, "hi", "name", "Anna"); s != "Hallo Anna" {
		t.Errorf("text %q", s)
	}
	bad := Catalog{"a": {English: "{x}", German: "{y}"}, "b": {English: "only"}}
	if err := bad.Check(); err == nil {
		t.Error("a catalog with a missing text and another value passes")
	}
}
