package sessions

import (
	"time"
)

// Snapshot stores metadata only for emitted observations. Later patches update
// the same observation IDs without counting model metrics a second time.
// The latest 4096 observations per source bound memory for long-lived sessions.
type traceSnapshot struct {
	size    int64
	mod     time.Time
	done    map[string][32]byte
	ends    map[string]time.Time
	floor   time.Time
	order   []string
	gemini  *geminiTraceState
	settled bool
	oc      *ocTraceState
}
