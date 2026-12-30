package usage

import (
	"github.com/yetone/magpie/internal/sessions"
	"time"
)

// summarize is Summarize over given records.
func summarize(p Period, now time.Time, recs []Record) Summary {
	var first time.Time
	keys := map[string]bool{}
	for _, r := range recs {
		if !r.IsRejected() && (first.IsZero() || r.Time.Before(first)) {
			first = r.Time
		}
		if r.ProviderKeyID != "" {
			keys[r.Provider] = true
		}
	}
	return summarizeFrom(p, now, first, keys, func(fn func(Record)) {
		for _, r := range recs {
			fn(r)
		}
	})
}

// ledger is Ledger over given records.
func ledger(since time.Time, f Filter, recs []Record) (rows []Row, sum Totals, agents []string) {
	rows, sum, agents, _ = ledgerWith(since, f, recs, nil)
	return rows, sum, agents
}

// gatewayMatches correlates gateway records and session log calls.
func gatewayMatches(recs []Record, logs []sessions.Call) map[int]bool {
	matched, _, _, _ := gatewayMatchesDetails(recs, logs)
	return matched
}
