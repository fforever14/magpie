package gui

import (
	"github.com/yetone/magpie/internal/sessions"
	"github.com/yetone/magpie/internal/usage"
	"net/http"
	"runtime/debug"
	"sync"
	"sync/atomic"
)

// The Usage pages read the request ledger and the calls' sources again.
// Their reads' leftovers go back once the pages rest (page_memory.go),
// and what the parsed sessions kept goes with them.

// historyAsked is what of the history the pages have asked for: the Usage
// ones (askedRequests, and askedUsage whose totals the index on disk has).
var historyAsked atomic.Uint32

const (
	askedRequests uint32 = 1 << iota
	// askedUsage is the Usage page's Overview (/api/usage), whose totals
	// the index on disk has: none of the calls is needed for it
	askedUsage
)

// forgetHistory lets go of what the Usage pages keep, and says whether
// there was any.
func forgetHistory() bool {
	return usage.ForgetPages() || sessions.ForgetParses()
}

// tightenGC collects hard while a page's read runs: a poll's reads
// allocated ~330 MB to keep ~105 MB, and at the default GOGC the heap grew
// to twice what it kept before a collection. No memory limit: held as
// close as what Go held, every poll collected over and over, 5x the CPU.
func tightenGC() func() {
	old := debug.SetGCPercent(10)
	var once sync.Once
	return func() {
		once.Do(func() { debug.SetGCPercent(old) })
	}
}

// coldTurn is h reading as it is: the Sessions page's warm-up it once
// took turns with is gone.
func coldTurn(h http.HandlerFunc) http.HandlerFunc { return h }
