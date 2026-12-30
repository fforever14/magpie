package agentplug

// Reload drops the agents loaded, so the next List loads them again. It is
// a test-only hook retained for external tests that need an immediate
// synchronous reset after writing plugins.json; production refreshes the
// cache off the request path in current and refresh.
func Reload() {
	loadMu.Lock()
	cur.Store(nil)
	nextCheck.Store(0)
	loadMu.Unlock()
}
