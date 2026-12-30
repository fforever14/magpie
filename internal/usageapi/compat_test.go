package usageapi

import (
	"time"

	"github.com/yetone/magpie/internal/usage"
)

// DayOf is the day date (YYYY-MM-DD; "" for today) in zone (nil is this
// computer's). A day after today is an error.
func DayOf(date string, zone *time.Location) (Day, error) { return SpanOf("", date, zone) }

// State is the Usage page's gateway summary of a period.
func State(p usage.Period) Usage { return stateOf(usage.Summarize(p)) }
