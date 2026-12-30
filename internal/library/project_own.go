package library

import (
	"context"
	"fmt"
	"maps"
	"os"
	pathpkg "path"
	"path/filepath"
	"slices"
	"sort"
)

// OwnResource is something the project's own files already give an agent,
// that magpie didn't place (#7245, #7247): shown read-only, never changed
// or taken away. Credentials never go in it: a server's URL, arguments and
// environment stay in the project's file, only its transport is read.
type OwnResource struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Agent       string `json:"agent,omitempty"`
	Event       string `json:"event,omitempty"`
	Description string `json:"description,omitempty"`
	Transport   string `json:"transport,omitempty"`
	// Library is, for a skill, what the library has by its folder's name:
	// "same" a skill with the very same files, "other" another, "" none.
	// Take over offers the library's own for the first and refuses the
	// second (ProjectSkillTakeOver)
	Library string `json:"library,omitempty"`
}

// ownResources reads, by kind (skills, servers, hooks, subagents), what the
// project's folder has that magpie didn't write. A file it can't read or a
// link out of the folder is left out: unknown, never a wrong list.
func (p *Project) ownResources() map[string][]OwnResource {
	guard := p.guard()
	out := map[string][]OwnResource{"skills": p.ownSkillsAll(guard)}
	ids := make([]string, 0, len(projectMCPFiles))
	for id := range projectMCPFiles {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	seen := map[string]bool{}
	for _, id := range ids {
		rel, format := p.mcpRel(id)
		if seen[rel] {
			continue
		}
		seen[rel] = true
		out["servers"] = append(out["servers"], p.ownServers(guard, id, rel, format)...)
	}
	for k, rows := range out {
		if len(rows) == 0 {
			delete(out, k)
		}
	}
	return out
}

// ownSkillsAll are the skills of the project's own in every folder an
// agent reads a project's skills from.
func (p *Project) ownSkillsAll(guard *folderGuard) []OwnResource {
	var dirs []string
	for _, rel := range projectSkillsDirs {
		if !slices.Contains(dirs, rel) {
			dirs = append(dirs, rel)
		}
	}
	sort.Strings(dirs)
	var out []OwnResource
	for _, rel := range dirs {
		out = append(out, p.ownSkillsWith(guard, rel)...)
	}
	return out
}

func (p *Project) ownSkills(rel string) []OwnResource {
	return p.ownSkillsWith(p.guard(), rel)
}

func (p *Project) ownSkillsWith(guard *folderGuard, rel string) []OwnResource {
	dir := filepath.Join(p.Dir, filepath.FromSlash(rel))
	if !exists(dir) || guard.inside(dir) != nil {
		return nil
	}
	var out []OwnResource
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		path := rel + "/" + e.Name()
		abs := filepath.Join(dir, e.Name())
		if slices.Contains(p.Placed, path) || ours(abs, e.Name()) || guard.insideUncached(abs) != nil {
			continue
		}
		if m, ok := readMeta(abs); ok {
			name := e.Name()
			if m.Name != "" {
				name = m.Name
			}
			out = append(out, OwnResource{Name: name, Path: path, Description: m.Description})
		}
	}
	return out
}

func (p *Project) ownServers(guard *folderGuard, id, rel string, format mcpFormat) []OwnResource {
	abs := filepath.Join(p.Dir, filepath.FromSlash(rel))
	if !exists(abs) || guard.insideUncached(abs) != nil {
		return nil
	}
	f := &mcpFile{Path: abs, Format: format}
	entries, err := f.entries()
	if err != nil {
		return nil
	}
	var out []OwnResource
	for name, entry := range entries {
		if slices.Contains(p.Wrote[rel], name) || id == "codex" && slices.Contains(p.CodexOff, name) {
			continue
		}
		row := OwnResource{Name: name, Path: rel, Agent: id}
		if s, ok := f.decode(name, entry); ok {
			row.Transport = s.Transport
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ProjectSkillEverywhere gives a skill of the project's own (ownSkills) to
// the agents user-wide, which only the user does, on that one skill
// (jasonidae on X): magpie never raises one by itself, nor one several
// projects have. The library links the project's folder as it is, as an
// install from a folder does, so its files stay the project's and an edit
// made there is what every agent gets; the project keeps it as its own.
// It goes to the agents here that read the folder it is in, in a project.
func ProjectSkillEverywhere(ctx context.Context, dir, rel string) (*Result, error) {
	l, err := load()
	if err != nil {
		return nil, err
	}
	p := l.project(dir)
	if p == nil {
		return nil, fmt.Errorf("no project %s", dir)
	}
	folder := pathpkg.Dir(rel)
	if !slices.Contains(slices.Collect(maps.Values(projectSkillsDirs)), folder) ||
		!slices.ContainsFunc(p.ownSkills(folder), func(o OwnResource) bool { return o.Path == rel }) {
		return nil, fmt.Errorf("%s has no skill of its own at %s", p.Dir, rel)
	}
	var agents []string
	for _, t := range Targets() {
		if !t.Gone && t.Skills != "" && ProjectSkillsDir(t.Agent.ID) == folder && !slices.Contains(agents, t.Agent.ID) {
			agents = append(agents, t.Agent.ID)
		}
	}
	if len(agents) == 0 {
		return nil, fmt.Errorf("no agent here reads a project's %s", folder)
	}
	abs := filepath.Join(p.Dir, filepath.FromSlash(rel))
	return InstallSkillsCtx(ctx, filepath.Dir(abs), []string{filepath.Base(abs)}, agents)
}
