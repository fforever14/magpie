package sessions

import (
	"sync"
	"sync/atomic"
	"time"
)

// TraceSession names a readable local transcript, independently of whether it
// has produced any observations. Header inspection never emits history/bodies.
type TraceSession struct{ Agent, ID string }

// TraceSessionIndex shares one discovery snapshot across all request IDs and
// polling. The caller that wins refresh performs directory I/O; other
// concurrent requests use the snapshot without waiting for that scan.
// Its zero value is usable; no state is shared between exporters or stores.
type TraceSessionIndex struct {
	refresh  sync.Mutex
	snapshot atomic.Pointer[traceIdentitySnapshot]
	headers  map[string]traceHeaderCache
}
type traceIdentitySnapshot struct {
	at       time.Time
	sessions map[TraceSession]bool
}
type traceHeaderCache struct {
	size    int64
	mod     time.Time
	session TraceSession
	ok      bool
}

// TraceIdentityTTL is how long Visible reuses a discovery scan, a miss
// included, before scanning the transcripts again. Tests that need a
// cached miss to stay cached for a whole request lengthen it.
var TraceIdentityTTL = 2 * time.Second
