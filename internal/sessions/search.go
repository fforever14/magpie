package sessions

import (
	"bufio"
	"encoding/json"
	"errors"
	"github.com/yetone/magpie/internal/settings"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Searching what was said: the Sessions page's filter finds a session by a
// word of its conversation, not only by its title, folder, id or model
// (YOU on Discord: gateway sessions are named ses_…, and what was said is
// how they are remembered). Each session's own file is read only as far as
// its first match; a file that doesn't hold the words at all, as bytes, is
// left after one pass without decoding a line of it.

// Hit is where a session said what was searched for: a few words either
// side of the match, on one line.
type Hit struct {
	Role   string `json:"role"`
	Kind   string `json:"kind"`
	Before string `json:"before"`
	Match  string `json:"match"`
	After  string `json:"after"`
}

const (
	hitBefore = 36  // runes kept before a match
	hitAfter  = 120 // and after it
)

// errFound stops a read at the first match a reader would want.
var errFound = errors.New("found")

// hitSpan is the most runes a match spans to take in every term: further
// apart, the first of them is the match.
const hitSpan = 80

// matcher keeps the best hit of the parts it is told: the first said, else
// the first anywhere.
type matcher struct {
	needle string
	hit    Hit
	found  bool
}

// ---- a gateway session's title ----------------------------------------------

// gatewayTitles keeps a recorded session's title by the file it was read
// from: its first line is written once and never again.
var gatewayTitles sync.Map // path -> string

// gatewayIdentityTitles keeps a resolved non-empty title by root, oldest
// active day, and identity so repeated listings skip gatewayMu and ReadDir.
var gatewayIdentityTitles sync.Map // "root\x00firstDay\x00ident" -> string

const gatewayTitleLines = 8

// GatewayTitler is GatewayTitle for a listing's many sessions: whether
// magpie recorded anything at all is asked once, not once a session. A
// Stat and the folder's name for each of ~5000 gateway sessions on each
// poll were ~80 MB of 90 s of polls (#2278).
func GatewayTitler() func(agent, id string) string {
	root := gatewayDir()
	if _, err := os.Stat(root); err != nil {
		// nothing recorded at all, as for most
		return func(string, string) string { return "" }
	}
	// which days each session was recorded on, read once a listing, when
	// its first title is asked: kept for ever (wangdepan on X), there may be
	// years of day folders, more than each session can look in
	cutoff := gatewayCutoff(settings.Shared(), time.Now())
	var once sync.Once
	var where map[string][]string
	return func(agent, id string) string {
		if agent == "" || id == "" {
			return ""
		}
		once.Do(func() { where = gatewayWhere(root, cutoff) })
		return gatewayTitleIn(root, where[gatewayIdentity(agent, id)], agent, id)
	}
}

// gatewayWhere is each recorded session's days after cutoff, by its
// identity, oldest first.
func gatewayWhere(root string, cutoff time.Time) map[string][]string {
	gatewayIndexReads.Add(1)
	where := map[string][]string{}
	days, _ := gatewayDays(root, cutoff)
	for i := len(days) - 1; i >= 0; i-- {
		entries, _ := os.ReadDir(filepath.Join(root, days[i]))
		for _, e := range entries {
			if e.IsDir() {
				where[e.Name()] = append(where[e.Name()], days[i])
			}
		}
	}
	return where
}

// gatewayTitleIn is the title of a session recorded on days (oldest first).
func gatewayTitleIn(root string, days []string, agent, id string) string {
	if len(days) == 0 {
		return ""
	}
	ident := gatewayIdentity(agent, id)
	idKey := root + "\x00" + days[0] + "\x00" + ident
	if t, ok := gatewayIdentityTitles.Load(idKey); ok {
		return t.(string)
	}
	gatewayMu.Lock()
	defer gatewayMu.Unlock()
	for _, day := range days {
		dir := filepath.Join(root, day, ident)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var names []string
		for _, e := range entries {
			if e.Type().IsRegular() && (strings.HasSuffix(e.Name(), ".json") || e.Name() == "turns.jsonl") {
				names = append(names, e.Name())
			}
		}
		// the per-turn files of before are older than a day's turns.jsonl
		sort.Slice(names, func(i, j int) bool {
			if (names[i] == "turns.jsonl") != (names[j] == "turns.jsonl") {
				return names[j] == "turns.jsonl"
			}
			return names[i] < names[j]
		})
		for _, name := range names {
			path := filepath.Join(dir, name)
			if t, ok := gatewayTitles.Load(path); ok {
				if ts := t.(string); ts != "" {
					gatewayIdentityTitles.Store(idKey, ts)
					return ts
				}
				continue
			}
			t, whole := gatewayFileTitle(path, agent, id)
			if t != "" || whole {
				gatewayTitles.Store(path, t)
			}
			if t != "" {
				gatewayIdentityTitles.Store(idKey, t)
				return t
			}
		}
	}
	return ""
}

// gatewayFileTitle reads a recorded file's first turns for the user's first
// words; whole says the answer won't change as the file grows.
func gatewayFileTitle(path, agent, id string) (title string, whole bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", false
	}
	end, err := gatewayCompleteSize(f, info.Size())
	if err != nil {
		return "", false
	}
	scan := bufio.NewScanner(io.LimitReader(f, end))
	scan.Buffer(make([]byte, 64<<10), gatewayTurnMax+1)
	lines := 0
	for scan.Scan() {
		lines++
		var turn GatewayTurn
		if json.Unmarshal(scan.Bytes(), &turn) == nil && turn.Agent == agent && turn.Session == id {
			if t := firstAsked(turn.Input); t != "" {
				return t, true
			}
		}
		if lines >= gatewayTitleLines {
			return "", true
		}
	}
	return "", !strings.HasSuffix(path, ".jsonl")
}

// firstAsked is the first thing the user wrote in a request: not a tag an
// agent wraps its context in, nor an image.
func firstAsked(parts []Part) string {
	for _, p := range parts {
		if p.Role != "user" || p.Kind != "text" {
			continue
		}
		s := strings.TrimSpace(p.Text)
		if typed, _, ok := wbTyped(s); ok && strings.HasPrefix(s, "<") {
			// WorkBuddy's context and the user's words in one block
			s = typed
		}
		if s == "" || strings.HasPrefix(s, "<") || strings.HasPrefix(s, "# AGENTS.md") || s == "[image]" {
			continue
		}
		if t := untagged(s); t != "" {
			return t
		}
	}
	return ""
}
