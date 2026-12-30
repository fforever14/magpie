package gui

import (
	"encoding/json"
	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/sessions"
	"github.com/yetone/magpie/internal/settings"
	"net/http"
	"slices"
	"sort"
)

// Which agents' session history magpie may read (RustCats on X): the
// Sessions page asks once on a fresh install, and Settings changes it per
// agent later. sessions.Reads is the gate every reader asks.

type readAgentJSON struct {
	Agent string `json:"agent"`
	Name  string `json:"name"`
	Icon  string `json:"icon"`
	On    bool   `json:"on"`
	// New: found here and not read, and never turned off on its own
	// (settings.SessionReads.Kept): an agent installed after "allow
	// selected", or one left off in its list (baysonfox on X: Antigravity
	// 2.0's sessions and calls showed only through the gateway, agy CLI's
	// always). The Sessions page and Usage › Requests ask about these once.
	New bool `json:"new,omitempty"`
}

type readsJSON struct {
	// Asked: the user said which agents may be read (or the install read
	// them all before there was a choice)
	Asked bool `json:"asked"`
	// All: every agent, those found later too, unless one is turned off
	All bool `json:"all"`
	// Found: the agents with session history on this computer, and those
	// the user named
	Found []readAgentJSON `json:"found"`
	// Gateway: gateway mode, which reads no agent's files here whatever
	// the choice (ownSessionsOff), so nothing is asked and none is found
	Gateway bool `json:"gateway,omitempty"`
}

func readsNow() readsJSON {
	r := sessions.SettleReads()
	if s := settings.Shared().SessionReads; s != nil {
		r = s
	}
	out := readsJSON{Found: []readAgentJSON{}, Gateway: ownSessionsOff()}
	if r != nil {
		out.Asked, out.All = r.Asked, r.All
	}
	agents := sessions.Found()
	here := slices.Clone(agents)
	if r != nil {
		for a := range r.Agents {
			if !slices.Contains(agents, a) {
				agents = append(agents, a)
			}
		}
	}
	looks := map[string]agent.Look{}
	for _, a := range looksAll() {
		looks[a.ID] = a
	}
	for _, a := range agents {
		j := readAgentJSON{Agent: a, Name: a, Icon: "generic", On: r.Reads(a)}
		if r != nil && r.Asked && !j.On {
			j.New = !r.Kept[a] && slices.Contains(here, a)
		}
		if l, ok := looks[a]; ok {
			j.Name, j.Icon = l.Shared, l.Icon
		}
		out.Found = append(out.Found, j)
	}
	sort.SliceStable(out.Found, func(i, j int) bool { return out.Found[i].Name < out.Found[j].Name })
	return out
}

func sessionReadsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sessions/reads", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, readsNow())
	})
	// {all, agents: {id: on}}: all, when sent, is whether an agent not
	// named is read (allow all sends true, allow selected false), and each
	// agent named is read or not; either way the choice is made (asked).
	mux.HandleFunc("POST /api/sessions/reads", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			All    *bool           `json:"all"`
			Agents map[string]bool `json:"agents"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 16384)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := sessions.SetReads(in.All, in.Agents); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, readsNow())
	})
	// this machine's own recording consent, kept when the slim-down took
	// the Sessions page away (settings.GatewayConversations): an upgrade
	// that had recording on keeps writing until it is turned off here, and
	// clear wipes what was written and stops the saving of turns captured
	// before it
	mux.HandleFunc("POST /api/sessions/recording", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			On    bool `json:"on"`
			Clear bool `json:"clear"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1024)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := sessions.SetGatewayRecording(in.On, in.Clear); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"recording": settings.Shared().GatewayConversations, "has": sessions.HasGatewayConversations()})
	})
}
