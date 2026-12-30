package sessions

import (
	"sync"
	"sync/atomic"
	"time"
)

// gatewayIndexReads counts the walks of the recording store's day folders
// (gatewayWhere), for the tests: a listing makes one, not one a session.
var gatewayIndexReads atomic.Int64

// GatewayRecords is what magpie recorded of the gateway's sessions,
// indexed once, when first asked, for one listing: each session's title
// and the size of what is kept of it. The Sessions page asked
// GatewayTitle once a row, and each call walked every day folder of the
// store again; with ~12,000 sessions over weeks of days that was most of
// a request (choco9527 on Discord). The size of only the rows a page
// shows is read, not a walk of every file kept.
type GatewayRecords struct {
	root   string
	cutoff time.Time
	none   bool
	once   sync.Once
	// where: each identity's day folders, every day kept (expired ones not
	// pruned yet too, which a size counts and a title doesn't), oldest
	// first
	where map[string][]string
}
