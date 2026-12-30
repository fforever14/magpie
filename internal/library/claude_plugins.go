package library

import (
	"errors"
	"os"
	"path/filepath"
)

// Claude Code's own plugin files (read only): what the agents' own
// plugins view (library.ReadNative) reads of what Claude Code installed
// through its /plugin marketplaces. Nothing of magpie's is written into
// them, and they are not carried between computers.

func claudeSettings() string  { return filepath.Join(claudeDir(), "settings.json") }
func claudeInstalled() string { return filepath.Join(claudeDir(), "plugins", "installed_plugins.json") }

// readClaudeJSON is a file of Claude Code's as JSON: nil when there is
// none or it is empty, an error when it can't be read as an object.
func readClaudeJSON(path string) ([]byte, error) {
	doc, err := readJSONFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return doc, err
}
