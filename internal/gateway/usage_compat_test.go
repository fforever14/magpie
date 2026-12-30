package gateway

import (
	"bufio"
	"encoding/json"
	"os"
	"time"

	"github.com/yetone/magpie/internal/usage"
)

// usageLoad is the test baseline's read of the usage log: every complete
// record from since on, as the log file holds it.
func usageLoad(since time.Time) []usage.Record {
	f, err := os.Open(usage.Path())
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []usage.Record
	reader := bufio.NewReaderSize(f, 64<<10)
	for {
		b, err := reader.ReadBytes('\n')
		if err != nil {
			break
		}
		var r usage.Record
		if json.Unmarshal(b, &r) == nil && !r.IsProbe() && (since.IsZero() || !r.Time.Before(since)) {
			out = append(out, r)
		}
	}
	return out
}

// usageLedger reads a period's calls through the production ledger reader.
func usageLedger(p usage.Period, f usage.Filter) (rows []usage.Row, sum usage.Totals, agents []string) {
	l := usage.LedgerOfAt(p, f, usage.Clock())
	return l.Rows, l.Sum, l.Agents
}
