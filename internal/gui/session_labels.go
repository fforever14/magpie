package gui

import (
	"github.com/yetone/magpie/internal/labels"
	"github.com/yetone/magpie/internal/usage"
	"github.com/yetone/magpie/internal/usageapi"
)

// The user's own labels on sessions (internal/labels): put on on the
// Sessions page, and picked by on the Usage page's Sessions and Requests.

// sessionLabels are the labels as they are now, none when they can't be
// read: a page is drawn without them, and putting one on says why.
func sessionLabels() labels.View {
	v, _ := labels.Read()
	return v
}

// labelPick is whether a session is under label, nil when none is picked.
func labelPick(label string) func(agent, session string) bool {
	if label == "" {
		return nil
	}
	v := sessionLabels()
	return func(agent, session string) bool { return v.Has(agent, session, label) }
}

// labelRequests puts each request's session's labels on it, and every label
// in use on the page, to pick by.
func labelRequests(l *usageapi.Ledger) {
	v := sessionLabels()
	if v.None() {
		return
	}
	l.Labels = v.Counts()
	for i := range l.Rows {
		l.Rows[i].Labels = v.Of(l.Rows[i].Agent, l.Rows[i].Session)
	}
}

// titleRequests puts its session's title on each request made on another
// computer that shares them.
func titleRequests(l *usageapi.Ledger) {
	of := map[string]map[string]string{}
	for i := range l.Rows {
		r := &l.Rows[i]
		if r.Computer == "" || r.Session == "" {
			continue
		}
		ts, ok := of[r.Computer]
		if !ok {
			ts = usage.SharedTitlesOf(r.Computer)
			of[r.Computer] = ts
		}
		r.Title = ts[r.Agent+":"+r.Session]
	}
}
