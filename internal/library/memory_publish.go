package library

import (
	"context"
	"log"
	"sync"
	"time"
)

// publishDue is one pass of the day's due memory publish: what agents
// saved to memory meanwhile, when a day has passed since the last
// (memory.PublishDue keeps its own day's pace; the empty-settings
// protection holds, as for every automatic write).
func publishDue() {
	if res, err := PublishMemory(true); err != nil {
		log.Println("library: memory:", err)
	} else if res != nil {
		for _, p := range res.Problems {
			log.Println("library: memory:", p.Agent, p.What, p.Error)
		}
	}
}

// publishLoop starts the day's-due publish once per process: the web
// entries reach it both through the backend's own start and through
// StartWeb's startBackend, and without the guard a process that does
// both would run two loops.
var publishLoop sync.Once

// KeepPublishedMemory starts publishDue every interval until ctx ends,
// once per process: the desktop app's backend starts it, and so do the
// serve and web entries — whoever comes first owns the loop and its
// context; the rest return at once. The start only launches the loop and
// never waits in it: a caller here has its own polling to run.
func KeepPublishedMemory(ctx context.Context, interval time.Duration) {
	publishLoop.Do(func() {
		go func() {
			t := time.NewTicker(interval)
			defer t.Stop()
			for ctx.Err() == nil {
				publishDue()
				select {
				case <-ctx.Done():
				case <-t.C:
				}
			}
		}()
	})
}
