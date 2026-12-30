package library

import (
	"github.com/yetone/magpie/internal/agent"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An agent in a WSL distro that keeps everything in its own folder —
// Hermes Agent first (#1323) — is the library's to give to as on this
// machine: skills copied into its folder in the distro, MCP servers into
// its config there, and never a Windows program.
func TestWSLOwnFolderTargets(t *testing.T) {
	sandbox(t)
	root := t.TempDir()
	h := filepath.Join(root, "home", "me")
	write(t, filepath.Join(h, ".omp", "agent", "config.yml"), "{}\n")
	write(t, filepath.Join(h, ".config", "opencode", "opencode.json"), "{}\n")
	write(t, filepath.Join(h, ".claude", "settings.json"), "{}\n")
	t.Cleanup(agent.FakeWSL(map[string]string{
		"Ubuntu": "home:/home/me\ndir:.omp\nbin:omp\ndir:.config/opencode\nbin:opencode\ndir:.claude\n",
	}, map[string]string{"Ubuntu": root}))

	want := map[string][2]string{ // MCP, skills
		"omp@wsl:Ubuntu":      {".omp/agent/mcp.json", ".omp/agent/skills"},
		"opencode@wsl:Ubuntu": {".config/opencode/opencode.json", ".config/opencode/skills"},
	}
	for id, w := range want {
		tg := targetByID(id)
		if tg == nil {
			t.Errorf("%s isn't a target: %v", id, ids(Targets()))
			continue
		}
		if tg.MCP == nil || tg.MCP.Path != filepath.Join(h, w[0]) || !tg.MCP.WSL || tg.MCP.Distro != "Ubuntu" || tg.Skills != filepath.Join(h, w[1]) || tg.Copy || tg.Store != filepath.Join(h, ".local/share/magpie/skills") || tg.Agent.ID != id {
			t.Errorf("%s: %+v (mcp %+v)", id, tg, tg.MCP)
		}
	}
	// OpenCode there reads the distro's Claude Code skills, not this machine's
	if tg := targetByID("opencode@wsl:Ubuntu"); tg != nil && (len(tg.SkillsAlso) != 1 || tg.SkillsAlso[0] != "claude@wsl:Ubuntu") {
		t.Errorf("opencode@wsl reads skills of %v", tg.SkillsAlso)
	}

	src := filepath.Join(home(), "src", "skills")
	skill(t, filepath.Join(src, "pdf"), "pdf", "Read PDFs")
	const oc = "opencode@wsl:Ubuntu"
	ok(t)(InstallSkills(src, []string{"pdf"}, []string{oc}))
	p := filepath.Join(h, ".config/opencode/skills/pdf")
	if to, err := os.Readlink(p); err != nil || !ours(p, "pdf") || !strings.Contains(to, "magpie/skills/pdf") {
		t.Fatalf("opencode@wsl has no link to the distro's copy of the skill: %q %v", to, err)
	}
	if _, err := os.Lstat(filepath.Join(home(), ".config/opencode/skills/pdf")); !os.IsNotExist(err) {
		t.Errorf("this machine's OpenCode got it: %v", err)
	}
	ok(t)(SaveServer("", Server{Name: "fetch", Transport: "stdio", Command: "uvx", Args: []string{"mcp-server-fetch"}, Agents: []string{oc}}))
	if s := read(t, filepath.Join(h, ".config/opencode/opencode.json")); !strings.Contains(s, "fetch") || !strings.Contains(s, "uvx") {
		t.Errorf("opencode@wsl opencode.json:\n%s", s)
	}
	res, err := SaveServer("", Server{Name: "win", Transport: "stdio", Command: `C:\Program Files\nodejs\npx.cmd`, Args: []string{"x"}, Agents: []string{oc}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Problems) != 1 || res.Problems[0].Agent != oc {
		t.Errorf("problems: %+v", res.Problems)
	}
	if strings.Contains(read(t, filepath.Join(h, ".config/opencode/opencode.json")), "npx") {
		t.Error("the Windows program was given to opencode@wsl")
	}
}
