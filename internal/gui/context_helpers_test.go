package gui

import (
	"net/http"

	"github.com/yetone/magpie/internal/gateway"
)

func contextOf(routes []gateway.Route, days int) ctxJSON {
	recs := make([]ctxRec, len(routes))
	for i, r := range routes {
		recs[i] = recOf(r, true)
	}
	return contextOfRecs(recs, days)
}

func contextRecs(r *http.Request, days int) (out []ctxRec, stamp string) {
	ctxKept.Lock()
	defer ctxKept.Unlock()
	return contextRecsLocked(r, days)
}
