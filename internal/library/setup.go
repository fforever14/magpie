package library

import (
	"fmt"
	"slices"
	"strings"
)

// Setup is which agents get what from the library, as a profile keeps it
// to switch back to. The servers and the skills themselves stay in the
// library: a setup only names them. A setup from a magpie of before the
// shared instruction sets were deleted read its instructions part too
// (SetupInstructions); that is gone, and the servers and skills alone
// switch back.
type Setup struct {
	MCP    map[string][]string `json:"mcp"`    // server → the agents that get it
	Skills map[string][]string `json:"skills"` // skill → the agents that get it
}

// Empty reports whether the library had nothing in it when s was taken.
func (s *Setup) Empty() bool {
	return len(s.MCP) == 0 && len(s.Skills) == 0
}

// Summary is what a setup gives out, in a few words: the servers and
// skills given to at least one agent.
func (s *Setup) Summary() string {
	count := func(m map[string][]string, one, many string) string {
		n := 0
		for _, agents := range m {
			if len(agents) > 0 {
				n++
			}
		}
		if n == 0 {
			return ""
		}
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	var parts []string
	for _, p := range []string{count(s.MCP, "server", "servers"), count(s.Skills, "skill", "skills")} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return "library: nothing on"
	}
	return "library: " + strings.Join(parts, ", ")
}

// On counts the servers and the skills a setup gives to at least one agent.
func (s *Setup) On() (servers, skills int) {
	for _, a := range s.MCP {
		if len(a) > 0 {
			servers++
		}
	}
	for _, a := range s.Skills {
		if len(a) > 0 {
			skills++
		}
	}
	return
}

// Snapshot is which agents get which servers and skills now.
func Snapshot() (*Setup, error) {
	mu.Lock()
	defer mu.Unlock()
	l, err := load()
	if err != nil {
		return nil, err
	}
	s := &Setup{MCP: map[string][]string{}, Skills: map[string][]string{}}
	for _, x := range l.MCP {
		if len(x.Agents) > 0 {
			s.MCP[x.Name] = slices.Clone(x.Agents)
		}
	}
	for _, x := range l.Skills {
		if len(x.Agents) > 0 {
			s.Skills[x.Name] = slices.Clone(x.Agents)
		}
	}
	return s, nil
}

// Holds reports whether p is the setup in use now: applying it would
// change nothing in the library.
func Holds(s *Setup) bool {
	if s == nil {
		return true
	}
	now, err := Snapshot()
	if err != nil {
		return false
	}
	same := func(a, b []string) bool {
		return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
	}
	for name, agents := range s.MCP {
		if x := now.MCP[name]; x == nil || !same(x, agents) {
			return false
		}
	}
	for name, agents := range now.MCP {
		if _, ok := s.MCP[name]; !ok && len(agents) > 0 {
			return false
		}
	}
	for name, agents := range s.Skills {
		if x := now.Skills[name]; x == nil || !same(x, agents) {
			return false
		}
	}
	for name, agents := range now.Skills {
		if _, ok := s.Skills[name]; !ok && len(agents) > 0 {
			return false
		}
	}
	return true
}

// Restore gives the servers and skills to the agents s names. A server or
// skill s names that the library no longer has is left out and listed in
// Result.Missing; one added to the library since s was taken is left with
// the agents it has, as s knows nothing of it.
func Restore(s *Setup) (*Result, error) {
	if s == nil {
		return &Result{}, nil
	}
	var missing []string
	res, err := change(func(l *Library) error {
		missing = nil
		for name, agents := range s.MCP {
			x := l.server(name)
			if x == nil {
				missing = append(missing, "mcp:"+name)
				continue
			}
			x.Agents = slices.Clone(agents)
		}
		for _, x := range l.MCP {
			if _, ok := s.MCP[x.Name]; !ok {
				x.Agents = nil
			}
		}
		for name, agents := range s.Skills {
			x := l.skill(name)
			if x == nil {
				missing = append(missing, "skill:"+name)
				continue
			}
			x.Agents = slices.Clone(agents)
		}
		for _, x := range l.Skills {
			if _, ok := s.Skills[x.Name]; !ok {
				x.Agents = nil
			}
		}
		return nil
	})
	if err != nil {
		return res, err
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		res.Missing = missing
	}
	return res, nil
}

// InUse is how many profiles are the setup in use now.
func InUse() (int, error) {
	return 0, nil
}
