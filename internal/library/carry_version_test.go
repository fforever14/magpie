package library

import (
	"testing"
)

// A backup's library version gate refuses everything that isn't a format
// this build reads: the older, wider Library's (0), a version from before
// it (negative — a signed field's malformed value), and one from a newer
// magpie.
func TestCheckVersionRefusesEveryForeignFormat(t *testing.T) {
	for _, v := range []int{-2, -1, 0, bundleV + 1, 99} {
		b := &Bundle{V: v}
		if err := b.CheckVersion(); err == nil {
			t.Errorf("V=%d: refused not, want an error", v)
		}
	}
	if err := (&Bundle{V: bundleV}).CheckVersion(); err != nil {
		t.Errorf("V=%d: %v", bundleV, err)
	}
}
