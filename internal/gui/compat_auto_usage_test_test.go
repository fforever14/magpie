package gui

import (
	"github.com/yetone/magpie/internal/usage"
	"testing"
	"time"
)

func holdUsageClock(t *testing.T, at time.Time) time.Time {
	t.Helper()
	old := usage.Clock
	usage.Clock = func() time.Time { return at }
	t.Cleanup(func() { usage.Clock = old })
	return at
}
