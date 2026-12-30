package sessions

import (
	"cmp"
	"sort"
	"strings"
	"time"
)

// ExternalModel and ExternalSession are read-only session projections from a
// request ledger such as the gateway. They intentionally carry no file or
// resume capability.
type ExternalModel struct {
	Model string
	Tokens
	Cost   float64
	Priced bool
}
type ExternalSession struct {
	Agent, ID   string
	Title       string // what it was first asked (GatewayTitle); its id when ""
	Start, Last time.Time
	Models      []ExternalModel
	Daily       []ExternalDayUsage
	Tokens
	Cost     float64
	Unpriced int
}

// MergeExternal adds external sessions to a file-backed listing. Native
// sessions win on the exact Agent+ID identity and external entries are kept
// read-only (no file of the agent's to resume or open) with a gateway transcript
// reader; magpie's own record of one is deleted by DeleteGateway.
func MergeExternal(native []Session, external []ExternalSession) []Session {
	added := externalAdded(native, external)
	out := make([]Session, len(native), len(native)+len(added))
	copy(out, native)
	out = append(out, added...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Last.After(out[j].Last) })
	return out
}

// externalAdded are the external sessions MergeExternal adds to native, in
// external's order.
func externalAdded(native []Session, external []ExternalSession) []Session {
	// keyed by the pair: the set grown an append at a time was ~200 MB in
	// 80s of polls (#2278)
	type agentID struct{ agent, id string }
	seen := make(map[agentID]struct{}, len(native))
	for _, s := range native {
		for _, k := range GatewayKeys(s) {
			if agent, id, ok := strings.Cut(k, "|"); ok {
				seen[agentID{agent, id}] = struct{}{}
			}
		}
	}
	var not []ExternalSession
	for _, e := range external {
		if _, dup := seen[agentID{e.Agent, e.ID}]; !dup {
			not = append(not, e)
		}
	}
	return externalSessions(not)
}

// externalSessions are external's sessions as a list shows them, those
// with an agent and an id, in external's order.
func externalSessions(external []ExternalSession) []Session {
	names := desktopExternalTitles(external)
	var out []Session
	for _, e := range external {
		if e.Agent == "" || e.ID == "" {
			continue
		}
		out = append(out, externalSession(e, names))
	}
	return out
}

// externalSession is e as a list shows it; names are
// desktopExternalTitles'.
func externalSession(e ExternalSession, names map[string]string) Session {
	return ExternalRow(e, names, make([]Model, 0, len(e.Models)))
}

// ExternalRow is e as a list shows it, named from names (ExternalNames),
// its models in models' room.
func ExternalRow(e ExternalSession, names map[string]string, models []Model) Session {
	name := ""
	if len(names) > 0 {
		var room [96]byte
		name = names[string(append(append(append(room[:0], e.Agent...), '|'), e.ID...))]
	}
	s := Session{ReadOnly: true, Gateway: true, Transcript: true, Agent: e.Agent, ID: e.ID, Title: cmp.Or(name, e.Title, e.ID), Start: e.Start, Last: e.Last, Models: models[:0], Unpriced: e.Unpriced}
	for _, m := range e.Models {
		s.Models = append(s.Models, Model{Model: m.Model, Tokens: m.Tokens, Cost: m.Cost, Priced: m.Priced})
		s.Tokens.add(m.Tokens)
	}
	s.Cost = e.Cost
	return s
}

// desktopExternalTitles are the names an app saved for its sessions among
// external, by Agent|ID: Claude Desktop's (DesktopTitles), PI-Desktop's
// (PIDesktopTitles, #1967) and Orca's (orcaTitlesFor). They come before the
// gateway's recorded first prompt.
func desktopExternalTitles(external []ExternalSession) map[string]string {
	return ExternalNames(len(external), func(i int) (string, string) { return external[i].Agent, external[i].ID })
}

// ExternalNames are desktopExternalTitles of n sessions, who(i) being the
// i'th's agent and id.
func ExternalNames(n int, who func(i int) (agent, id string)) map[string]string {
	var ids, pi, orca []string
	// Orca's names are asked for by a key made for each: only where there
	// are some
	path, mask := OrcaTitleDBPath(), orcaMask()
	for i := range n {
		agent, id := who(i)
		if agent == "claude-desktop" {
			ids = append(ids, id)
		} else if isPIDesktop(agent) {
			pi = append(pi, id)
		} else if path != "" && orcaAgentBit(agent)&mask != 0 {
			orca = append(orca, agent+":"+id)
		}
	}
	out := map[string]string{}
	for id, name := range DesktopTitles(ids) {
		out["claude-desktop|"+id] = name
	}
	if len(pi) > 0 {
		names := PIDesktopTitles(pi)
		for i := range n {
			if agent, id := who(i); isPIDesktop(agent) && names[id] != "" {
				out[agent+"|"+id] = names[id]
			}
		}
	}
	for k, n := range orcaTitlesAt(path, orca, mask) {
		agent, id, _ := strings.Cut(k, ":")
		out[agent+"|"+id] = n.name
	}
	return out
}

// MergeExternalStats appends external daily usage and session summaries to a
// Stats snapshot. It is deliberately data-only so callers can keep their own
// source and pricing policy.
type ExternalDayUsage struct {
	Date, Agent, Cwd, Model string
	Tokens
	Cost   float64
	Priced bool
}
