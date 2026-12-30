package gui

import (
	"github.com/yetone/magpie/internal/sessions"
	"github.com/yetone/magpie/internal/tune"
)

func tuneFromCalls(cs []sessions.Call) []tune.Call {
	out := make([]tune.Call, 0, len(cs))
	for i := range cs {
		if c, ok := tune.FromCall(&cs[i]); ok {
			out = append(out, c)
		}
	}
	return out
}
