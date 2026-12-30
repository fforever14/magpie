package sessions

import (
	"errors"
	"github.com/yetone/magpie/internal/settings"
	"os"
	"path/filepath"
	"time"
)

// Managing sessions: every session of one agent, to look through and pick
// up again, and to delete — which never deletes. A deleted session's files
// are moved into magpie's own trash folder (<magpie dir>/trash/sessions/),
// with a note of where each came from, and a restore moves them back.
//
// Only the agents whose sessions are files of their own can be deleted:
// Claude Code's (and Qoder's and WorkBuddy's, kept the same way), Codex's,
// Pi's, omp's, Cursor CLI's (a chat's folder, its store and meta.json),
// DeepSeek Harness's (a session's folder, and its listing's cached row) and
// Droid's (a transcript and its .settings.json, and its subagents'; Droid's
// own session index is a cache it rebuilds from those files, as it does
// when it deletes an empty draft itself; zachzhao1984 on Discord) and
// Antigravity CLI's (agy: a conversation's brain folder, conversations/<id>.db
// and annotations/<id>.pbtxt, what agy's own delete removes; ysm119 on
// Discord) and Grok Build's (a session's folder whole, and its subagents'
// folders beside it, whose text Grok Build also copied into
// session_search.sqlite: that index's rows go first, grokSearchRowsDrop,
// and a session whose row can't be taken out stays where it is; #3003).
// agy's conversation_summaries.db and jetbox_summaries_proto.pb,
// which it keeps open, keep the row, and agy lists no conversation whose
// files are gone, as a restore brings it back to its /resume list. A
// restored Grok Build session is whole again, and the index rows it dropped
// (kept whole in the trash entry's grok_search.json) go back with it.
// Hermes's, Alma's and OpenMausBot's are rows in a database the agent keeps open and
// writes, so they are only listed, and so are OpenCode's and ZCode's, and
// Cline's, whose sessions.db lists a session whose files are gone. Kimi Code's are
// folders, but session_index.jsonl, which Kimi writes, names each one. A
// Claude Desktop (Cowork) session is a Claude Code folder inside a session
// Desktop keeps and lists itself. The agents' indexes are left as they are: Codex's
// session_index.jsonl (names by thread id) and its state database, and
// Claude Code's history.jsonl (the prompts typed, for the up arrow), are
// written by the agent while it runs, and a name or a prompt left for a
// session that is gone does nothing.

// Managed is a session as the management page lists it: what List has, and
// how big its files are, how many messages it has, and whether it can be
// deleted.
type Managed struct {
	Session
	Size      int64 `json:"size"`
	Messages  int   `json:"messages"`
	Files     int   `json:"files"`
	Deletable bool  `json:"deletable"`
	// Forget: Delete takes it off the list, its agent's files untouched
	Forget bool `json:"forget,omitempty"`
	// Permanent: Delete runs the agent's own command (e.g. `opencode session
	// delete`) to remove the session permanently rather than moving files to
	// magpie's trash, so Trash cannot restore it.
	Permanent bool `json:"permanent,omitempty"`
	// Undeletable: why a session of an agent whose sessions can be deleted
	// can't be: "cursor-editor", a chat Cursor's editor keeps in its own
	// database, or "read-only" (rowDeletable). The page says it on the
	// row's delete, never by leaving the control out (ysm119 on Discord).
	Undeletable string `json:"undeletable,omitempty"`
	// Pending: a file of it is still being read for the first time, and
	// what it spent and its messages aren't counted yet (the Sessions page
	// answers before such a read, manage_quick.go)
	Pending bool `json:"pending,omitempty"`
	// Codex: the provider the session was made with, and the one its Codex
	// uses now, whose sessions alone its history lists (#887)
	Provider     string `json:"provider,omitempty"`
	UsesProvider string `json:"uses_provider,omitempty"`
}

// AgentCount is an agent with sessions on this computer, and how many.
type AgentCount struct {
	Agent     string `json:"agent"`
	Count     int    `json:"count"`
	Deletable bool   `json:"deletable"`
}

// ActiveWindow is how recently a session's file may have been written for
// it to count as in use, and not be deleted.
const ActiveWindow = time.Minute

// ErrActive is a session still being written: its agent may be running it.
var ErrActive = errors.New("the session was written to in the last minute; it may still be running")

// ManageAsk is what the session management page asks for. Its functions run
// under the sessions lock and must not call back into this package.
type ManageAsk struct {
	// Native are the agents whose own sessions' ids Keeps is told, each id
	// a request can name one by (as NativeIDs), before Pick is asked.
	Native map[string]bool
	Keeps  func(agent, id string)
	// Pick, given the counts, names the agent to list ("" for none,
	// EveryAgent for all of them).
	Pick func([]AgentCount) string
	// Page, given that agent's rows, names the ones the page shows; nil
	// shows every one. With EveryAgent it is asked again when reading the
	// rows it named moved them.
	Page func(ManagedRows) []int
}

// ManagedRows are the sessions of the agent the management page shows, or
// of every agent, newest first (those of one moment by id, then agent and
// path), before they are made whole. They are only good until
// ManageAsk.Page returns.
type ManagedRows struct {
	lists []*agentRows
	order []rowAt // the rows of lists, newest first; nil for the only list's
}

// ManageView is the session management page, read in one pass over every
// agent's files: the agents with sessions, and the agent shown with the
// sessions of it asked for, in the order asked (as ListAgent makes them).
type ManageView struct {
	Agents   []AgentCount
	Agent    string
	Sessions []Managed
}

// readFor brings the parses of the files of all that want takes up to
// date: all of them, or, quick, as quickRead does, with pending the paths
// still being read. The files that have nothing to read, nearly every one
// on nearly every ask, are not listed.
func readFor(all []file, want func(*file) bool, quick bool) (pending map[string]bool, done func()) {
	var stale []file
	for i := range all {
		if f := &all[i]; want(f) && !f.cold {
			if s := parsed(f.path); unread(f, s) || unnamed(f, s) {
				stale = append(stale, *f)
			}
		}
	}
	if !quick {
		refresh(stale, all)
		return nil, func() {}
	}
	return quickRead(stale, all)
}

// idInFile says which agents' session ids are read from inside the
// session's file, not taken from its name (as assemble does). ZCode's are:
// its database rows are the files, a fork's and a subagent's filed under
// the session they ran in (ocRoots), which a request names by their own ids
// (subIDs, zcodeBareID).
func idInFile(agent string) bool {
	switch agent {
	case "codex", "pi", "raft", "cindy", "stepcode", "omp", "dsh", "grok", "droid", "zcode":
		return true
	}
	return false
}

// TrashDir is where deleted sessions are kept: <magpie dir>/trash/sessions.
func TrashDir() string { return filepath.Join(settings.Dir(), "trash", "sessions") }

// Trashed is a deleted session in magpie's trash.
type Trashed struct {
	Key     string    `json:"key"` // its folder in the trash, <agent>/<name>
	Agent   string    `json:"agent"`
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Cwd     string    `json:"cwd"`
	Last    time.Time `json:"last"`
	Deleted time.Time `json:"deleted"`
	Size    int64     `json:"size"`
	Items   []moved   `json:"items"`
	// Gateway: a session seen only through magpie's gateway, whose items
	// are the conversation text magpie recorded of it (gateway_delete.go)
	Gateway bool `json:"gateway,omitempty"`
	// Forgot: a session of an agent that is gone, taken off the list
	// (Forget); nothing of it was moved, Restore lists it again
	Forgot bool `json:"forgot,omitempty"`
	// CodexCatalog: a Codex thread's rows in the Codex app's catalog,
	// taken out with it and put back on Restore (codex_catalog.go)
	CodexCatalog []codexCatalogRow `json:"codex_catalog,omitempty"`
	// KeptCalls: the month files its calls' numbers were kept in
	// (kept_calls.go), "<agent>/<YYYY-MM>", taken out of on Restore
	KeptCalls []string `json:"kept_calls,omitempty"`
	// Hid: the gateway's records of a native session that Delete hid
	// (hideGateway), shown again on Restore
	Hid []hiddenGateway `json:"hid,omitempty"`
}

// moved is one file or folder of a session moved to the trash: where it
// was, and its name in the trash folder's files/.
type moved struct {
	From string `json:"from"`
	Name string `json:"name"`
}

// manifest is the note kept beside a trashed session's files.
const manifest = "session.json"

// recent says whether p, or anything in it, was written within ActiveWindow.
func recent(p string, now time.Time) bool {
	hot := false
	filepath.WalkDir(p, func(q string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if fi, err := d.Info(); err == nil && now.Sub(fi.ModTime()) < ActiveWindow {
			hot = true
			return filepath.SkipAll
		}
		return nil
	})
	return hot
}

// claudeDirOf is the Claude Code folder a session file at path is kept in
// (claudeFolderOf), ClaudeDir for one elsewhere.
func claudeDirOf(path string) string {
	if dir := claudeFolderOf(path); dir != "" {
		return dir
	}
	return ClaudeDir()
}
