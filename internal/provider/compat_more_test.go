package provider

import (
	"sync"
	"testing"
	"time"
)

func heldBuilding[T any](t *testing.T, key string, v T) (goAhead func(), got <-chan T) {
	t.Helper()
	started, ahead, out := make(chan struct{}), make(chan struct{}), make(chan T, 1)
	go func() {
		out <- heldOf(key, func() T { close(started); <-ahead; return v })
	}()
	<-started
	return sync.OnceFunc(func() { close(ahead) }), out
}

func ptr(t time.Time) *time.Time { return &t }
