package provider

import (
	"testing"
	"time"
)

func resetUsed(t *testing.T) {
	t.Helper()
	reset := func() {
		usedCache.Lock()
		usedCache.m, usedCache.at, usedCache.loading = map[string]map[string]Allowance{}, map[string]time.Time{}, map[string]chan struct{}{}
		usedCache.stale, usedCache.seen, usedCache.heard = nil, nil, nil
		usedCache.Unlock()
	}
	reset()
	t.Cleanup(func() {
		for {
			usedCache.Lock()
			done := usedCache.loading["codex"]
			usedCache.Unlock()
			if done == nil {
				break
			}
			<-done
		}
		reset()
	})
}
