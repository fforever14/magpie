package gui

import (
	"encoding/json"
	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/proc"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Open in terminal on an Agents row (coolmantou on Discord): the page
// sends only the agent's id, and the line Terminal runs is made here from
// the agent's own program. A path that spells shell commands runs that
// program and nothing else, and an id that isn't an agent's opens nothing.
// A desktop app's row has no command to open, and neither has an agent in
// a WSL distro off Windows: no Open in terminal.
func TestAgentCommandNeedsAProgram(t *testing.T) {
	sandboxHome(t)
	proc.Forget()
	t.Cleanup(proc.Forget)
	wsl := &agent.Agent{ID: "claude@wsl:Ubuntu", Bin: "claude", WSL: "Ubuntu"}
	for _, goos := range []string{"darwin", "linux", "windows"} {
		if run := agentLine(&agent.Agent{ID: "app", Name: "An app"}, "", goos); run != "" {
			t.Errorf("app on %s: %q", goos, run)
		}
		if run := agentLine(wsl, "", goos); (run != "") != (goos == "windows") {
			t.Errorf("wsl on %s: %q", goos, run)
		}
	}
	// a program name a shell would read more into is not sent into a distro
	if run := agentLine(&agent.Agent{ID: "x@wsl:U", Bin: "claude;rm", WSL: "U"}, "", "windows"); run != "" {
		t.Errorf("wsl with a bad name: %q", run)
	}
	// one that starts on magpie by its environment (agy) opens on that
	if run := agentCommand(&agent.Agent{ID: "agy", Bin: "agy", Launch: func() string { return "X=1 agy" }}); run != "X=1 agy" {
		t.Errorf("agy: %q", run)
	}
}

// revealHost is the app's windows, keeping what they were asked to show.
type revealHost struct {
	folderOnly
	shown *[]string
}

func (h revealHost) RevealFolder(p string) error { *h.shown = append(*h.shown, p); return nil }
func (h revealHost) OpenFolder(p string) error   { *h.shown = append(*h.shown, p); return nil }

// Show settings file on an Agents row (InkCoalW on X): the file shown is
// the agent's own, as detected. The page sends only the id; an id that
// isn't an agent's, or a path, shows nothing, and the page served to a
// browser shows nothing on the computer it runs on.
func TestAgentRevealShowsOnlyItsFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("claude here is a POSIX shell's program")
	}
	h := sandboxHome(t)
	dir := t.TempDir()
	prog := filepath.Join(dir, "claude")
	if err := os.WriteFile(prog, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	proc.Forget()
	t.Cleanup(proc.Forget)
	a, err := agent.Find("claude")
	if err != nil {
		t.Fatal(err)
	}
	if a.Path == "" || !strings.HasPrefix(a.Path, h) {
		t.Fatalf("claude's file is %q, not in the sandbox %q", a.Path, h)
	}
	if err := os.MkdirAll(filepath.Dir(a.Path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.Path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	var shown []string
	post := func(w Windows, id string) int {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"agent": id})
		rec := httptest.NewRecorder()
		Handler(w, nil).ServeHTTP(rec, httptest.NewRequest("POST", "/api/agents/reveal", strings.NewReader(string(b))))
		return rec.Code
	}
	for _, id := range []string{"nope", a.Path, "../claude", ""} {
		if code := post(revealHost{shown: &shown}, id); code == http.StatusNoContent || len(shown) != 0 {
			t.Fatalf("%q: %d, shown %q", id, code, shown)
		}
	}
	if code := post(webTab{}, "claude"); code == http.StatusNoContent {
		t.Fatalf("the browser's page showed a file: %d", code)
	}
	if code := post(revealHost{shown: &shown}, "claude"); code != http.StatusNoContent || len(shown) != 1 || shown[0] != a.Path {
		t.Fatalf("claude: %d, shown %q, want %q", code, shown, a.Path)
	}
	// not written yet: its folder
	os.Remove(a.Path)
	shown = nil
	if code := post(revealHost{shown: &shown}, "claude"); code != http.StatusNoContent || len(shown) != 1 || shown[0] != filepath.Dir(a.Path) {
		t.Fatalf("claude with no file: %d, shown %q", code, shown)
	}
}
