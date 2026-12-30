package gui

import (
	"github.com/yetone/magpie/internal/agentenv"
	"path/filepath"
	"testing"
)

func sandboxHome(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("PATH", "")
	for _, v := range agentenv.Vars {
		t.Setenv(v, "")
	}
	// Windows needs both for os.UserConfigDir and app-data readers; keeping
	// them under the sandbox keeps the machine's app data out of the test.
	t.Setenv("APPDATA", filepath.Join(h, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(h, "AppData", "Local"))
	// the sessions gate starts with no answer: one a test before left
	// (a web page's gate that found no agents in its HOME) turned at this
	// test's first listing, and the Reset that sent (ownTurned) dropped
	// the parses that listing was making
	ownWas.Store(0)
	return h
}

type folderOnly struct{ Windows }

func (folderOnly) OpenFolder(string) error { return nil }

type pickFolder struct {
	folderOnly
	dir string
}

func (p pickFolder) ChooseFolder(string) (string, error) { return p.dir, nil }
