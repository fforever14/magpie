package sessions

import (
	"context"
	"database/sql"
	"github.com/yetone/magpie/internal/catalog"
	"time"
)

// A search first brings the index up to date with the sessions there are.
// That asks of each only where it is and how far its file had got, so that
// is all the index lists of it (saidSession). A session is made whole, its
// title, its models and what it spent put together, when a search reads
// it: a search shows 20 of the thousands a long history has, and making
// each of them whole for it, and keeping them, was most of what it cost.

// saidSession is a session as the index lists it: where it is, and what
// says whether its file changed.
type saidSession struct {
	key       string // agent:id, what the index has it by
	agent, id string
	path      string
	last      time.Time
	size      int64   // the main file's
	total     int64   // its files' together
	mod       modTime // the newest of theirs
	// grow: its file is only ever added to (Claude Code's, Codex's), so
	// a longer one is read from where the last read ended
	grow bool
	// held: the index was seen to hold it as it is
	held   bool
	files  []file   // read under mu
	branch *Session // where it branched off (setBranch), nil for none
}

// saidSessions are every session whose conversation can be read, of the
// agents magpie may read, as the Sessions page lists them.
func saidSessions() []saidSession {
	storeMu.RLock()
	defer storeMu.RUnlock()
	mu.Lock()
	defer mu.Unlock()
	loadCache()
	defer useDBs()()
	files := allFiles()
	refresh(files, files)
	groups := groupFiles(files)
	copies, branches := ccFamily(files)
	titles, orca := codexTitleOf(), orcaTitleOf()
	reads := currentReads()
	out := make([]saidSession, 0, len(groups.lists))
	var renamed map[string]int // keys that aren't their files', by the id in the file
	for _, fs := range groups.lists {
		f := &fs[0]
		if copies[f.key] != "" || f.path == "" || !HasTranscript(f.agent) || !reads.Reads(f.agent) {
			continue
		}
		if f.agent == "agy" && agyRowOnly(f.path) {
			continue // not readable
		}
		if !saidAnything(fs) {
			if _, ok := assembleListed(fs, noPrice, titles, orca); !ok {
				continue
			}
		}
		ss := saidSession{agent: f.agent, id: sessionID(fs), path: f.path, last: lastOf(fs), files: fs}
		if ss.key = f.key; len(ss.key) != len(ss.agent)+1+len(ss.id) || ss.key[len(ss.agent)+1:] != ss.id {
			ss.key = ss.agent + ":" + ss.id
			if renamed == nil {
				renamed = map[string]int{}
			}
			renamed[ss.key] = 0
		}
		for i := range fs {
			ss.total += fs[i].size
			ss.mod = max(ss.mod, fs[i].mod)
			if fs[i].path == ss.path {
				ss.size = fs[i].size
			}
		}
		if head := branches[f.key]; head != "" {
			var b Session
			setBranch(&b, head, map[string][]file{head: groups.of(head)})
			ss.branch = &b
		}
		ss.grow = saidGrows(ss.agent, ss.path)
		out = append(out, ss)
	}
	if renamed == nil {
		return out
	}
	// two of one id: the index holds one session of a key, so the one last
	// used is listed
	n := 0
	for i := range out {
		if at, ok := renamed[out[i].key]; ok {
			if at > 0 {
				if out[i].last.After(out[at-1].last) {
					out[at-1] = out[i]
				}
				continue
			}
			renamed[out[i].key] = n + 1
		}
		out[n] = out[i]
		n++
	}
	clear(out[n:])
	return out[:n]
}

func noPrice(string) *catalog.Price { return nil }

// saidAnything says that assembleListed lists the session of fs, by what
// its files alone say. One they say nothing of may still have a name.
func saidAnything(fs []file) bool {
	for i := range fs {
		f := &fs[i]
		adjusted := f.m().antigravityUsage
		if adjusted != nil {
			return true
		}
		st := cache[f.path]
		if st == nil {
			continue
		}
		if m := st.more(); f.main && (st.Title != "" || m.First != "" || m.Named != "" || m.Custom != "") {
			return true
		}
		for _, t := range st.Models.all() {
			if !t.zero() {
				return true
			}
		}
	}
	return false
}

// saidWhole makes the sessions listed whole.
func saidWhole(list []*saidSession) []Session {
	if len(list) == 0 {
		return nil
	}
	storeMu.RLock()
	defer storeMu.RUnlock()
	mu.Lock()
	defer mu.Unlock()
	loadCache()
	defer useDBs()()
	titles, orca := codexTitleOf(), orcaTitleOf()
	out := make([]Session, len(list))
	for i, ss := range list {
		s, _ := assembleListed(ss.files, noPrice, titles, orca)
		if b := ss.branch; b != nil {
			s.Role, s.ParentSession, s.BranchOf = b.Role, b.ParentSession, b.BranchOf
		}
		out[i] = s
	}
	return out
}

// saidGrows: a session whose file (linesFile) is only added to, line by line.
func saidGrows(agent, path string) bool {
	switch agent {
	case "claude", "qoder", "qoder-cn", "codex":
		return !packed(path)
	}
	return false
}

// saidTodo is a session the index doesn't hold as it is, and what it holds
// of it.
type saidTodo struct {
	ss  *saidSession
	row saidRow
	had bool
}

// saidRowsMost is how many sessions' rows are asked for one at a time;
// for more than that the whole table is read.
const saidRowsMost = 200

// saidConn is the database, or the one connection to it a refresh asks
// and writes by.
type saidConn interface {
	BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	PrepareContext(context.Context, string) (*sql.Stmt, error)
}
