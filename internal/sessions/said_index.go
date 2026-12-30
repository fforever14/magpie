package sessions

import (
	"context"
	"database/sql"
	"errors"
	"github.com/yetone/magpie/internal/sqlitedb"
	"path/filepath"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// What was said in every agent's sessions, searched at once (cryingLiu on
// X): the Sessions page's search across agents, and the magpie-sessions
// MCP server's search_sessions, which lets an agent find what was said in
// another agent's session.
//
// Reading every session file for each query is what the one-agent search
// does (SearchSession over the agent's sessions, 8 s at most), and over
// every agent it would be tens of gigabytes a query: this computer's
// Claude Code history is 29 GB in 7,390 files, Codex's 8 GB. So the words
// in them (the user's and the model's text, and the tools called and what
// they answered, as read_session shows them; not the model's thinking)
// are kept in an index, said-v3.db beside sessions.json: an SQLite FTS5
// table that keeps no text, only which words are in which session
// (content='', detail='none'). It is made the first time a search asks,
// in the background, the newest sessions first, and kept up to date from
// then on as sessions.json is: a Claude Code or Codex file that grew is
// read from where the last read ended, any other session again whole
// when its files changed. A search asks the index which sessions hold
// every word, then reads only those, the newest first, with
// SearchSession, for the hit and the words round it; the index is never
// the answer, only which files are worth reading.
//
// Words are a letter-or-digit run, matched by their start ("auth" finds
// "authentication", not "oauth"); Chinese, Japanese and Korean have no
// spaces, so each two characters side by side are a word there. Text
// with URL escapes is kept with them undone too. An agent
// magpie may not read (Reads) is left out of the index the next time it
// is brought up to date, and out of every answer at once.

// SaidHit is one session a search found, and the words round where.
type SaidHit struct {
	Session Session `json:"session"`
	Hit     Hit     `json:"hit"`
}

// SaidFound is what a search over every agent's sessions found: hits,
// the newest session first. Indexed of Total sessions are in the index;
// fewer while it is first made, when only those were searched. Cut: there
// may be more hits than were looked for. Listing: the sessions to index
// are still being found, the first time on a long history, so Indexed and
// Total don't say yet how much was searched.
type SaidFound struct {
	Hits    []SaidHit `json:"hits"`
	Indexed int       `json:"indexed"`
	Total   int       `json:"total"`
	Cut     bool      `json:"cut,omitempty"`
	// Slow: the search's time to read the sessions ran out before it
	// read all that may say it (Cut too); a higher limit finds no more
	Slow    bool `json:"slow,omitempty"`
	Listing bool `json:"listing,omitempty"`
	// Searched is how many of them were searched: when it was Cut, only
	// those last used since the last one read
	Searched int `json:"-"`
	// LeftOut are the sessions that ran the search (SearchSaidSince's
	// not) and say it too, as agent:id
	LeftOut []string `json:"left_out,omitempty"`
}

// ErrNoWords: a search with no letter or digit to look for.
var ErrNoWords = errors.New("nothing to search for")

const (
	// saidStale: an index brought up to date this recently is searched
	// as it is (the page searches as the reader types)
	saidStale = 10 * time.Second
	// saidWait is how long a search waits for the index to be brought up
	// to date; one still being made first is searched as far as it got
	saidWait = 2 * time.Second
	// saidChunk is how many words of one read go in one row
	saidChunk = 50_000
	// saidRowBytes is how much of a file that grows a row's words are read
	// from at most, but for a longer line
	saidRowBytes = 4 << 20
	// saidWordMax is the runes of a word kept: a long run (a hash, base64)
	// is found by its start
	saidWordMax = 32
)

type saidIndex struct {
	where func() string // the index's file
	list  func() []saidSession
	whole func([]*saidSession) []Session // those of list, whole

	idle time.Duration // how long it stays open unread, 0 for ever (a test's)

	mu       sync.Mutex
	db       *sql.DB
	conn     *sql.Conn // a refresh's, which version is of
	version  int64     // SQLite's data_version when the last refresh began
	file     string
	running  chan struct{} // closed when the refresh running ends
	at       time.Time     // when the last refresh began
	sessions []saidSession // the last refresh's list, only read since
	indexed  int
	total    int
	listed   bool        // the sessions to index were found once
	quit     atomic.Bool // the refresh running stops at its next session
	using    int         // searches that read db now
	used     time.Time   // when the last of them ended
	watched  bool        // idleCheck is to run
	// relist is closed once the sessions idleCheck let go of are listed again
	relist chan struct{}
}

var saidIdx = &saidIndex{where: SaidPath, list: saidSessions, whole: saidWhole, idle: saidIdle}

// SaidPath is the index's file.
//
// said-v1.db held the words of the text alone, so a word only a tool's
// call or answer had wasn't found (cryingLiu on X: tool output can be
// read but not searched); v2 holds them too, made anew, and v1's files
// are taken away when it is opened. v3 holds the words of text with URL
// escapes undone too (lucgry on Discord: api.example.com didn't find
// %2Fapi.example.com), which v2 never read, so it is made anew again.
// v4 keeps where in its session's file each row's words were read, so a
// search reads those lines alone and not a file that may be gigabytes, and
// never held the base64 of the pictures a Codex tool answered with, which
// made v3 as large as gigabytes itself (#2278).
func SaidPath() string { return filepath.Join(filepath.Dir(CachePath()), "said-v4.db") }

// saidOld are the files of the indexes before SaidPath's.
var saidOld = []string{"said-v1.db", "said-v2.db", "said-v3.db"}

// ForgetSaid closes the index, so a test's HOME can go: a refresh
// running stops after the session it is reading.
func ForgetSaid() {
	saidIdx.quit.Store(true)
	defer saidIdx.quit.Store(false)
	saidIdx.mu.Lock()
	run := saidIdx.running
	saidIdx.mu.Unlock()
	if run != nil {
		<-run
	}
	saidIdx.mu.Lock()
	defer saidIdx.mu.Unlock()
	saidIdx.close()
	saidIdx.file, saidIdx.indexed, saidIdx.total = "", 0, 0
	saidIdx.listed = false
	saidIdx.listedAgain()
}

// close closes the index's database. x.mu is held.
func (x *saidIndex) close() {
	closeSaid(x.db, x.conn)
	x.db, x.conn, x.sessions, x.at = nil, nil, nil, time.Time{}
}

func closeSaid(db *sql.DB, conn *sql.Conn) {
	if conn != nil {
		conn.Close()
	}
	if db != nil {
		db.Close()
	}
}

// saidTuned has FTS5 write and merge less while the index is filled: it
// gathers up to 4 MB of a batch's words before it writes them as a segment (1
// by itself), and merges segments once there are eight of a size, not four. A
// word is then looked up in a few segments more, which a search doesn't feel.
// The index keeps both, so they are written once.
var saidTuned = []string{
	`INSERT INTO said(said, rank) SELECT 'hashsize', 4194304 WHERE NOT EXISTS (SELECT 1 FROM said_config WHERE k = 'hashsize' AND v = 4194304)`,
	`INSERT INTO said(said, rank) SELECT 'automerge', 8 WHERE NOT EXISTS (SELECT 1 FROM said_config WHERE k = 'automerge' AND v = 8)`,
}

// saidIdle is how long the index stays open once nothing searches it: its
// connections' page caches (~16 MB after a few searches), and the list of the
// sessions, which holds on to the parses the cache lets go of (cacheIdle,
// ~14 MB). The next search opens it again.
const saidIdle = 3 * time.Minute

// saidGiveBack returns what the index held to the system once it is closed: a
// test's says when.
var saidGiveBack = func() {
	sqlitedb.GiveBack()
	debug.FreeOSMemory()
}

// listedAgain lets the searches that wait for the list go on. x.mu is held.
func (x *saidIndex) listedAgain() {
	if x.relist != nil {
		close(x.relist)
		x.relist = nil
	}
}

// saidRow is what the index holds of a session.
type saidRow struct {
	path, sig string
	upto      int64
}

// cxReasoning is the type of a Codex reasoning item's line, which holds
// its thoughts encrypted; a word in a JSON string has its quotes escaped,
// so a line holding this is that item
var cxReasoning = []byte(`"type":"reasoning"`)

// saidKind is what a word saidWords tells is.
type saidKind uint8

const (
	saidRun   saidKind = iota // a run of letters and digits
	saidPair                  // two CJK characters side by side
	saidLast                  // the last CJK character of several
	saidAlone                 // a CJK character with none beside it
)

// saidLow is an ASCII letter or digit as the index keeps it, lowered; 0
// for any other character.
var saidLow = func() (low [utf8.RuneSelf]byte) {
	for c := range low {
		switch {
		case 'a' <= c && c <= 'z' || '0' <= c && c <= '9':
			low[c] = byte(c)
		case 'A' <= c && c <= 'Z':
			low[c] = byte(c) + 'a' - 'A'
		}
	}
	return low
}()

// saidReadMost is how long a search reads the files the index named.
const saidReadMost = 6 * time.Second

// saidReading is done when that time is up. A var for tests, as
// saidReadOnce is.
var saidReading = func(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, saidReadMost)
}

// saidReadOnce is how much of a session searchLines reads before it looks
// at the time again: a disk others are at gives no more than this in 100 ms.
var saidReadOnce int64 = 8 << 20

// saidPick is which sessions a search reads: agent's alone when it is
// given, none of not's when it is, and those last used at since or after;
// and what of them, all that was said or what the user typed.
type saidPick struct {
	agent, not string
	since      time.Time
	typed      bool // only what the user typed (SearchSessionTyped)
}
