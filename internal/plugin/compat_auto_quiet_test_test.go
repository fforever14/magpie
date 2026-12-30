package plugin

import (
	"testing"
)

func forgetSilent(t *testing.T) {
	t.Helper()
	clear := func() {
		lastSilentMu.Lock()
		defer lastSilentMu.Unlock()
		lastSilent = map[string]bool{}
	}
	clear()
	t.Cleanup(clear)
}
