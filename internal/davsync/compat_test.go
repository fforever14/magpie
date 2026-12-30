package davsync

import (
	"time"
)

// SavedPassword is Configure's look at the saved password for c, with c's
// own left empty.
func SavedPassword(c Config) (kept, needed bool) {
	old, ok := Load()
	if !ok {
		return false, false
	}
	c.Password = ""
	return password(old.saved(c), c)
}

// backoff is how long Run waits after a sync that ended with err.
func backoff(err error, prev time.Duration) time.Duration { return backoffFrom(err, prev, Every) }
