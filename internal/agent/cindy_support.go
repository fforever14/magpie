package agent

import (
	"os"
	"path/filepath"
	"slices"
	"time"
)

// What is left of Cindy's support: its data folders and the copies of
// Claude Code and Codex it bundles beside them, which magpie leaves alone
// and keeps out of the rows those folders would otherwise stand for.
// Cindy itself is no agent of magpie's any more.

// brandIdentity.ts, Cindy 0.1.148): the cn build keeps Electron's default
// folder, Cindy, from productName; the global build moves it to
// CindyGlobal before anything is read (regionUserData.ts). Both are
// Cindy.app on a Mac.
var cindyBuilds = []struct{ dir, id string }{{"Cindy", "com.xd.cindycn"}, {"CindyGlobal", "com.xd.cindy"}}

// CindyFolders are the data folders of both of Cindy's builds, here or not.
func CindyFolders() []string {
	d, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	var out []string
	for _, b := range cindyBuilds {
		out = append(out, filepath.Join(d, b.dir))
	}
	return out
}

// cindyUsed is when Cindy last wrote its database in d (cindy-local-v1.db
// before a sign-in, cindy-<account>.db after, and the -wal and -shm beside
// them), zero when d holds none. That database is what says a build keeps
// its data in d: the global build makes the cn build's folder too, for
// what the two share (shared-system-skills, shared-skill-mutation-locks,
// shared-worktree-recycle-journals: built-in-skill-activation.ts,
// sharedMutationLease.ts and recycleJournal.ts write them under appData's
// Cindy whatever the build), and magpie's own writes there made
// codex-home and pi-agent-home in it.
func cindyUsed(d string) time.Time {
	var at time.Time
	ps, _ := filepath.Glob(filepath.Join(d, "cindy-*.db*"))
	for _, p := range ps {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.ModTime().After(at) {
			at = fi.ModTime()
		}
	}
	return at
}

// CindyData reports whether d is a folder a build of Cindy keeps its data
// in (cindyUsed), not only one it or magpie made files in.
func CindyData(d string) bool { return !cindyUsed(d).IsZero() }

func cindyDirs() []string {
	type folder struct {
		path  string
		used  time.Time
		there bool
		app   bool
	}
	var fs []folder
	both := 0
	for _, p := range CindyFolders() {
		f := folder{path: p, used: cindyUsed(p), there: isDir(p)}
		if !f.used.IsZero() {
			both++
		}
		fs = append(fs, f)
	}
	if both > 1 && removedOS == "darwin" {
		for i := range fs {
			fs[i].app = macBundle(desktopApp{id: cindyBuilds[i].id, names: []string{"Cindy.app"}})
		}
	}
	slices.SortStableFunc(fs, func(a, b folder) int {
		switch {
		case a.used.IsZero() != b.used.IsZero():
			return trueFirst(!a.used.IsZero(), !b.used.IsZero())
		case a.used.IsZero():
			return trueFirst(a.there, b.there)
		case a.app != b.app:
			return trueFirst(a.app, b.app)
		}
		return b.used.Compare(a.used)
	})
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.path
	}
	return out
}

// cindyClaudeHere reports whether Cindy has its own Claude Code here.
func cindyClaudeHere() bool { return cindyBundled("claude-code", exe("claude")) }

// cindyCodexHere reports whether Cindy has its own Codex here.
func cindyCodexHere() bool { return cindyBundled("codex-package", "bin", exe("codex")) }

// cindyBundled reports whether either of Cindy's data folders has its own
// copy of an agent: <folder>/<kind>/<version>/<rel…>, the program itself
// and not only its version folder (a download not finished).
func cindyBundled(kind string, rel ...string) bool {
	for _, d := range cindyDirs() {
		vs, err := os.ReadDir(filepath.Join(d, kind))
		if err != nil {
			continue
		}
		for _, v := range vs {
			if v.IsDir() && isFile(filepath.Join(append([]string{d, kind, v.Name()}, rel...)...)) {
				return true
			}
		}
	}
	return false
}

// trueFirst orders true before false.
func trueFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	default:
		return 1
	}
}
