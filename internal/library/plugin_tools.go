package library

import (
	"fmt"
	"github.com/yetone/magpie/internal/settings"
	"slices"
)

// PluginServerOn hides a plugin's tools from every agent, or shows them
// again (chengming0v0 on Discord: a plugin's tools no agent should see,
// the plugin kept for its providers). Hidden, no agent is given the
// server, nor an app at the MCP router's address, and the agents it had
// are kept (Paused); shown again, they get it back. With none kept (it was given to none when added, or
// taken from each agent in the Library), on gives it to the agents the MCP
// router's entry goes to, or with the router off or given to none, to every
// agent shown that can take it, as the row's All chip in the Library does.
func PluginServerOn(pluginName string, on bool) (*Result, error) {
	return change(func(l *Library) error {
		var s *Server
		for _, x := range l.MCP {
			if x.Plugin == pluginName {
				s = x
			}
		}
		if s == nil {
			return fmt.Errorf("%s has no MCP server in the library", pluginName)
		}
		if !on {
			if !s.Hidden {
				s.Hidden, s.Paused, s.Agents = true, s.Agents, []string{}
			}
			return nil
		}
		if len(s.Agents) > 0 {
			s.Hidden, s.Paused = false, nil
			return nil
		}
		want := s.Paused
		if len(want) == 0 {
			want = l.hubAgents()
		}
		r := reachNow(l)
		if len(want) == 0 {
			hidden := settings.Load().AgentsHidden
			for _, a := range r.order {
				// another computer's agent (elsewhere.go) is given it
				// there, by a tick of its own
				if !r.hidden(a, hidden) && !r.away[a] {
					want = append(want, a)
				}
			}
		}
		var to []string
		for _, a := range want {
			// one kept from before goes back as it was: its distro may be
			// stopped, or its file unread just now
			if len(s.Paused) > 0 || r.takes(a, s) {
				to = append(to, a)
			}
		}
		if len(to) == 0 {
			return fmt.Errorf("no agent can take %s", s.Name)
		}
		s.Agents, s.Hidden, s.Paused = slices.Compact(slices.Sorted(slices.Values(to))), false, nil
		return nil
	})
}
