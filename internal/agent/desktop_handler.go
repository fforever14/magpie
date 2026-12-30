package agent

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/yetone/magpie/internal/proc"
)

// desktopHandler is the program the desktop entry name runs, looked for
// in dirs' applications/ as xdg-open does. xdg-mime names an entry that
// was written to mimeapps.list, which may never have been made, or whose
// program has moved since: Electron's setAsDefaultProtocolClient writes
// the name, and an AppImage that wasn't integrated has no entry. xdg-open
// then falls back to the browser, which opened a blank page instead of
// Cindy on Omarchy (geddy, 11-03). With no entry, exe is where the user's
// own would be, which isn't there; with its program gone, that program.
// An entry that can't be read is unknown.
func desktopHandler(name string, dirs []string) (exe string, found bool, err error) {
	if !strings.HasSuffix(name, ".desktop") || strings.ContainsAny(name, "/\\") {
		return "", true, nil
	}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		for _, rel := range entryPaths(name) {
			path := filepath.Join(dir, "applications", rel)
			b, rerr := os.ReadFile(path)
			if errors.Is(rerr, fs.ErrNotExist) {
				continue
			}
			if rerr != nil {
				return "", false, rerr
			}
			argv := desktopArgs(string(b), "")
			if len(argv) == 0 {
				// no Exec: xdg-open passes it by, as with none
				return path, true, nil
			}
			if filepath.IsAbs(argv[0]) {
				return argv[0], true, nil
			}
			if p, lerr := proc.LookPath(argv[0]); lerr == nil {
				return p, true, nil
			}
			return "", false, nil
		}
	}
	if len(dirs) == 0 || dirs[0] == "" {
		return "", false, nil
	}
	return filepath.Join(dirs[0], "applications", name), true, nil
}

// entryPaths are where under applications/ an entry's id can be: the
// id itself, or with its dashes standing for subfolders (kde-foo.desktop
// as kde/foo.desktop), as the Desktop Entry Specification names them.
func entryPaths(id string) []string {
	paths := []string{id}
	for i := 0; i < len(id); i++ {
		if id[i] == '-' {
			paths = append(paths, filepath.Join(strings.ReplaceAll(id[:i], "-", "/"), id[i+1:]))
		}
	}
	return paths
}
