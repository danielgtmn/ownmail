package control

import "testing"

func TestIsRelease(t *testing.T) {
	for v, want := range map[string]bool{
		"0.1.0": true, "1.2.3": true, "10.0.12": true,
		"dev": false, "": false, "edge-0123abc": false, "v0.1.0": false,
		"1.2": false, "1.2.3-rc.1": false, "01.2.3": false, "1.2.3 ": false,
		"1.2.3\n": false, "1234567890.0.0": false,
	} {
		if got := IsRelease(v); got != want {
			t.Errorf("IsRelease(%q) = %v, want %v", v, got, want)
		}
	}
}
