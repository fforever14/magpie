package library

import (
	"github.com/yetone/magpie/internal/agentenv"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/testenv"
	"os"
	"path/filepath"
	"testing"
)

// sandbox is a home with every agent magpie can give the library to, and
// nothing on PATH, so only these are found.
// agyHere sets Antigravity CLI up in home h: its folder, and agy where
// its installer puts it, ~/.gemini/bin, on no PATH. The folder alone is
// what an uninstall leaves (King_ FuFu on Discord), no target of the
func sandbox(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_CACHE_HOME", "")
	// Gemini CLI is found by its binary alone
	bin := filepath.Join(h, "bin")
	testenv.Program(t, filepath.Join(bin, "gemini"), "#!/bin/sh\n")
	write(t, filepath.Join(bin, "gemini.exe"), "")
	// the other fixture agents' CLIs beside their folders, as on a machine
	// where they are really installed: with the folder alone each would be
	// gone (CLIMissing, #2177) and no target of the library's. Only these:
	// a stand-in for an agent no folder here keeps would have it detected
	// by its binary alone in every test.
	for _, name := range []string{
		"claude", "codex", "opencode", "mimo", "deveco", "pi", "goose",
		"cursor-agent", "copilot", "crush", "dsh",
	} {
		testenv.Program(t, filepath.Join(bin, name), "#!/bin/sh\n")
		write(t, filepath.Join(bin, name+".exe"), "")
	}
	t.Setenv("PATH", bin)
	// never the machine's global node_modules
	roots := piGlobalRoots
	piGlobalRoots = func() []string { return nil }
	t.Cleanup(func() { piGlobalRoots = roots })
	for _, k := range agentenv.Vars {
		t.Setenv(k, "")
	}
	t.Setenv("APPDATA", "")
	t.Setenv("LOCALAPPDATA", "")
	// never the developer's own GitHub token, sent to a fake GitHub
	for _, k := range GitHubTokenEnv {
		t.Setenv(k, "")
	}
	for _, f := range []string{
		".claude/settings.json", ".codex/config.toml", ".gemini/settings.json",
		".config/opencode/opencode.json", ".config/mimocode/mimocode.json", ".config/deveco/deveco.jsonc", ".pi/agent/settings.json", ".config/goose/config.yaml",
		".cursor/cli-config.json", ".copilot/settings.json", ".config/crush/crush.json", ".dsh/profiles/web/cordis.patch.yml",
	} {
		write(t, filepath.Join(h, f), "")
	}
	// each server is written as the library has it: the telemetry
	// opt-outs, on by default, are turned on by the tests about them
	// (mcp_notrack_test.go, TestServerEveryFormat)
	if err := settings.SetMCPTelemetry(true); err != nil {
		t.Fatal(err)
	}
	// a sync the test set going in the background (resync) ends before
	// the folder and the environment above go: one still writing into
	// .config/magpie fails the folder's removal (#9117)
	t.Cleanup(resyncs.Wait)
	return h
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// ok fails the test on an error or a problem: ok(t)(SaveServer(…)).
func ok(t *testing.T) func(*Result, error) *Result {
	return func(r *Result, err error) *Result {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Problems) > 0 {
			t.Fatalf("problems: %+v", r.Problems)
		}
		return r
	}
}

func ids(ts []*Target) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.Agent.ID)
	}
	return out
}

// holdCLI puts a CLI of the given name in the sandbox's bin, beside the
// agent folder the test wrote: the folder alone is an uninstall that left
// it behind (#2177), and no target of the library's. An empty name is
// nothing, for an agent with no install command, which is never gone.
func holdCLI(t *testing.T, h, bin string) {
	t.Helper()
	if bin == "" {
		return
	}
	testenv.Program(t, filepath.Join(h, "bin", bin), "#!/bin/sh\n")
	write(t, filepath.Join(h, "bin", bin+".exe"), "")
}

// sandbox is a home with every agent magpie can give the library to, and
// nothing on PATH, so only these are found.
// agyHere sets Antigravity CLI up in home h: its folder, and agy where
// its installer puts it, ~/.gemini/bin, on no PATH. The folder alone is
// what an uninstall leaves (King_ FuFu on Discord), no target of the
// library's.
func agyHere(t *testing.T, h string) {
	t.Helper()
	write(t, filepath.Join(h, ".gemini", "antigravity-cli", "settings.json"), "{}")
	testenv.Program(t, filepath.Join(h, ".gemini", "bin", "agy"), "#!/bin/sh\n")
	write(t, filepath.Join(h, ".gemini", "bin", "agy.exe"), "")
}

// zcodeAppHere installs ZCode's app in home h, where magpie looks for it
// on macOS and Windows; there ~/.zcode alone is what an uninstall leaves.
func zcodeAppHere(t *testing.T, h string) {
	t.Helper()
	write(t, filepath.Join(h, "Applications", "ZCode.app", "Contents", "Info.plist"),
		"<plist><dict><key>CFBundleIdentifier</key><string>dev.zcode.app</string><key>CFBundleShortVersionString</key><string>4.2.0</string></dict></plist>")
	t.Setenv("LOCALAPPDATA", filepath.Join(h, "AppData", "Local"))
	write(t, filepath.Join(h, "AppData", "Local", "Programs", "ZCode", "ZCode.exe"), "MZ")
}

// almaHere makes Alma's data folder, which is what has it detected, and
// returns its USER.md.
func almaHere(t *testing.T, h string) string {
	t.Helper()
	t.Setenv("APPDATA", filepath.Join(h, "AppData", "Roaming"))
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(cfg, "alma"), 0o755)
	return filepath.Join(h, ".config", "alma", "USER.md")
}

// skill writes a skill's folder into dir: its SKILL.md and a script.
func skill(t *testing.T, dir, name, desc string) {
	write(t, filepath.Join(dir, "SKILL.md"), "---\nname: "+name+"\ndescription: "+desc+"\n---\n\n# "+name+"\n")
	write(t, filepath.Join(dir, "scripts/run.sh"), "echo hi\n")
}

// loaded is the library as it is on disk now.
func loaded(t *testing.T) *Library {
	t.Helper()
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	return l
}
