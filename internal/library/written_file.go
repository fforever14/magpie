package library

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/tidwall/jsonc"
	"github.com/yetone/magpie/internal/edit"
	"os"
	"path/filepath"
)

// File records kept of what magpie wrote into an agent or a project, so
// what it takes away is only ever its own: one changed since is the
// user's.

// SubagentFile is a file magpie wrote for an agent, each with the hash of
// what it wrote. Once the subagents', commands', rules' and sub-rules'
// files' record; now the projects' own agent files'.
type SubagentFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Hash string `json:"hash"`
}

// HookEntry is an entry magpie wrote into an agent's hooks, each exactly
// as written: one changed since is the user's. Kept for a project's
// HookRecs (project_own.go), of the hooks the project's folder wrote.
type HookEntry struct {
	Name  string          `json:"name"`
	Event string          `json:"event"`
	Entry json.RawMessage `json:"entry"`
}

// PiRec is an entry magpie wrote or adopted in a Pi settings.json, kept
// so a project takes its own out (project_shapes.go).
type PiRec struct {
	Source string          `json:"source"`
	Entry  json.RawMessage `json:"entry"`
	Orig   json.RawMessage `json:"orig,omitempty"`
}

// samePath is whether two paths are the same file (either may not exist).
func samePath(a, b string) bool {
	return a == b || (filepath.Clean(a) == filepath.Clean(b))
}

// readJSONFile reads a file of an agent's as JSON: nil when there is none
// or it is empty, an error when it can't be read as an object.
func readJSONFile(path string) ([]byte, error) {
	raw, err := edit.Read(path)
	if err != nil {
		return nil, err
	}
	raw = edit.TrimBOM(raw)
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	j := jsonc.ToJSON(raw)
	if !json.Valid(j) {
		return nil, fmt.Errorf("%s isn't JSON magpie can read: it is left as it is", path)
	}
	return j, nil
}

// pathsOf is a manifest's value for one kind of part: the folders named,
// as strings.
func pathsOf(v any) []string {
	switch x := v.(type) {
	case string:
		if x != "" {
			return []string{x}
		}
	case []any:
		var out []string
		for _, e := range x {
			if s, ok := e.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// exists is whether a file or folder is there.
func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
