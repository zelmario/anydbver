package unmodifieddocker

import "testing"

func TestPMMFloatingTag(t *testing.T) {
	for tag, want := range map[string]bool{"3": true, "3.11": true, "latest": true, "dev-latest": true, "3.11.0": false, "2.44.1": false} {
		if got := pmmFloatingTag(tag); got != want {
			t.Errorf("pmmFloatingTag(%q) = %v, want %v", tag, got, want)
		}
	}
}
