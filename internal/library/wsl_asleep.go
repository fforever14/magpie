package library

import (
	"encoding/json"
	"github.com/yetone/magpie/internal/agent"
	"slices"
	"strings"
	"sync"
)

// A stopped WSL distro's agents are no targets (wslTargetOf): their files
// can't be opened without starting the distro (#3896). The page lists them
// all the same (cybercaius on Discord: the MCP page knew a distro's agents
// only once WSL had started), from what magpie learnt of them while the
// distro ran (the places it gives each one instructions, MCP servers and
// skills, kept in wsl.json beside the probe's memory: shape), with the
// ticks the library has for them. A tick there is kept as any is, in
// library.json, and written into the distro the next time it runs (Woken):
// nothing is opened while it is stopped, and nothing starts it but the
// user.

// shape is what the library last knew of where a WSL agent keeps its
// instructions, MCP servers and skills, and what its MCP file can take: an
// AgentView's, so the page can show the agent's ticks while its distro is
// stopped.
type shape struct {
	Instructions string   `json:"instructions,omitempty"`
	MCP          string   `json:"mcp,omitempty"`
	Skills       string   `json:"skills,omitempty"`
	SkillsAlso   []string `json:"skillsAlso,omitempty"`
	MCPVia       string   `json:"mcpVia,omitempty"`
	NoSSE        bool     `json:"noSSE,omitempty"`
	NoRemote     bool     `json:"noRemote,omitempty"`
	CommandsOnly bool     `json:"commandsOnly,omitempty"`
	NoEnvRefs    bool     `json:"noEnvRefs,omitempty"`
	ToolsOff     bool     `json:"toolsOff,omitempty"`
	Startup      bool     `json:"startup,omitempty"`
	// Subagents is the folder its subagents are written to
	Subagents string `json:"subagents,omitempty"`
	// Windows: an agent on another computer that runs on Windows itself,
	// not in WSL (elsewhere.go), which a Windows program path reaches
	Windows bool `json:"windows,omitempty"`
}

// shapeKey is the key a WSL agent's shape is kept under in its distro's
// memory: one for each kind of agent (codex, omp#work).
func shapeKey(id string) string {
	kind, _, _ := strings.Cut(id, "@")
	return "library:" + kind
}

// keepShape remembers t's shape, t being an agent in a running distro.
func keepShape(t *Target) {
	a := t.Agent
	sh := shapeFrom(t)
	b, err := json.Marshal(sh)
	if err != nil {
		return
	}
	if string(b) != agent.WSLKept(a.WSL, shapeKey(a.ID)) {
		agent.WSLKeep(a.WSL, shapeKey(a.ID), string(b))
	}
}

// shapeOf is the shape kept for a, an agent in a stopped distro; nil when
// magpie never saw it with an instructions file, an MCP file, a skills
// folder or a subagents one.
func shapeOf(a *agent.Agent) *shape {
	var sh shape
	if json.Unmarshal([]byte(agent.WSLKept(a.WSL, shapeKey(a.ID))), &sh) != nil || sh.Instructions == "" && sh.MCP == "" && sh.Skills == "" && sh.Subagents == "" {
		return nil
	}
	return &sh
}

// reaches says whether the agent can be given s, as far as its shape
// tells (the page's reaches): what its file was found to read when the
// distro last ran. The rest (a header Codex reads only whole) is said by
// the sync that writes it, as for any agent.
func (sh *shape) reaches(s *Server) bool {
	switch {
	case sh.MCP == "":
		return false
	case s.Transport == "sse" && sh.NoSSE, s.Remote() && sh.NoRemote:
		return false
	case sh.NoEnvRefs && (s.Remote() && hasRef(s.Headers) || !s.Remote() && hasRef(s.Env)):
		return false
	case !s.Remote() && windowsPath.MatchString(s.Command) && !isBuiltinWSL(s) && !sh.Windows:
		return false
	}
	return true
}

// isAsleep says whether a is an agent in a WSL distro that isn't running
// now: wslTargetOf's nil.
func isAsleep(a *agent.Agent) bool {
	return a.WSL != "" && (a.Home == "" || !agent.WSLRunning(a.WSL))
}

// asleepView is a stopped distro's agent as the page lists it: by its
// shape, or, with none known and the library naming it, as one whose
// ticks can't be shown (Unseen); false for one the page leaves out.
func (l *Library) asleepView(a *agent.Agent) (AgentView, bool) {
	av := AgentView{ID: a.ID, Name: a.Name, Icon: a.Icon, Asleep: a.WSL}
	sh := shapeOf(a)
	if sh == nil {
		av.Unseen = true
		return av, l.names(a.ID)
	}
	av.MCP, av.Skills, av.SkillsAlso, av.MCPVia = sh.MCP, sh.Skills, sh.SkillsAlso, sh.MCPVia
	av.NoSSE, av.NoRemote, av.NoEnvRefs, av.ToolsOff, av.Startup, av.CommandsOnly = sh.NoSSE, sh.NoRemote, sh.NoEnvRefs, sh.ToolsOff, sh.Startup, sh.CommandsOnly
	if l.MCPHub && !sh.NoRemote && l.server(HubEntry) != nil && slices.ContainsFunc(l.MCP, func(s *Server) bool { return inHub(s, a.ID) }) {
		av.Hub = hubTaken
	}
	if sh.Skills != "" {
		// as a running one's: links to magpie's copy there, or copies
		_, av.HowOwn = l.SkillHow[a.ID]
		av.How = l.howOf(a.ID)
	}
	return av, true
}

// names says whether the library gives the agent id anything, or holds
// something it gave it.
func (l *Library) names(id string) bool {
	if a := l.Applied[id]; a != nil && (len(a.Skills) > 0 || len(a.MCP) > 0) {
		return true
	}
	return slices.ContainsFunc(l.Skills, func(s *Skill) bool { return slices.Contains(s.Agents, id) }) ||
		slices.ContainsFunc(l.MCP, func(s *Server) bool { return slices.Contains(s.Agents, id) })
}

// wake is which distros were last seen stopped (false) or running (true),
// by Woken and by the reads that left a stopped one's agents out.
var wake struct {
	sync.Mutex
	up map[string]bool
}

func noteUp(distro string, up bool) {
	wake.Lock()
	defer wake.Unlock()
	if wake.up == nil {
		wake.up = map[string]bool{}
	}
	wake.up[distro] = up
}
