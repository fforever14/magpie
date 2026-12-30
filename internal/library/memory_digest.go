package library

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/yetone/magpie/internal/edit"
	"github.com/yetone/magpie/internal/memory"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// The memory digest writer: what magpie writes into an agent's
// instructions file is the digest of what the agent saved to memory
// (memory.Digest), alone — the shared instruction sets and the per-agent
// extra texts are gone. Which agents are given it, and whether at all,
// is the memory settings (MemorySettings below), once
// Instructions.Agents and NoMemory.

// MemorySettings is the memory digest's own settings: the agents it is
// written into, and whether it is written at all. It was kept beside the
// shared instruction sets (Instructions.Agents, NoMemory) under
// library.json's "instructions" key; a library saved before the sets
// were deleted keeps its choice there, read once and moved (load).
type MemorySettings struct {
	// Agents are the agents the digest is written to; none is none.
	Agents []string `json:"agents,omitempty"`
	// NoMemory writes no digest, whatever Agents holds.
	NoMemory bool `json:"noMemory,omitempty"`
}

const (
	blockBegin = "<!-- magpie:begin · written by magpie from its Library -->"
	blockEnd   = "<!-- magpie:end -->"
)

// memoryDigest is memory's published digest for the agent, "" when
// NoMemory, or memory can't be read (syncMemory writes nothing then:
// unknown, not empty).
func (l *Library) memoryDigest(id string) string {
	if l.Memory.NoMemory {
		return ""
	}
	d, _ := memory.Digest(memoryAgent(id))
	return d
}

// memoryAgent is the agent an agent's memories are kept under: its id
// without where it runs (claude@wsl:Ubuntu is claude), as the gateway
// names the agents that save them.
func memoryAgent(id string) string {
	a, _, _ := strings.Cut(id, "@")
	return a
}

// PublishMemory makes what memory holds now the digest the agents are
// given (memory.Publish) and, when it changed, writes the digest into
// them again: a change the user made to memory. due publishes only when
// the last was a day ago (memory.PublishDue), for what agents saved
// meanwhile. nil, nil when nothing changed.
func PublishMemory(due bool) (*Result, error) {
	publish := memory.Publish
	if due {
		publish = memory.PublishDue
	}
	changed, err := publish()
	if err != nil || !changed {
		return nil, err
	}
	return syncPublishedMemory()
}

// SetMemoryDigestOmitWhy sets whether published memory digests omit
// "(why: ...)" rationale suffixes (keeping each memory's Why stored) and
// rewrites ticked agents' files when the digest changes (#7780).
func SetMemoryDigestOmitWhy(omit bool) (*Result, error) {
	changed, err := memory.SetDigestOmitWhy(omit)
	if err != nil || !changed {
		return nil, err
	}
	return syncPublishedMemory()
}

func syncPublishedMemory() (*Result, error) {
	mu.Lock()
	defer mu.Unlock()
	l, err := load()
	if err != nil {
		return nil, err
	}
	return syncMemoryLocked(l, false)
}

// MemoryTakeBack is the explicit undo the page and a bundle ask for:
// every target that has magpie's digest part, found or only recorded,
// loses it now, with each write's failure in the result.
func MemoryTakeBack() (*Result, error) {
	mu.Lock()
	defer mu.Unlock()
	l, err := load()
	if err != nil {
		return nil, err
	}
	return syncMemoryLocked(l, true)
}

// syncMemoryLocked is syncPublishedMemory with mu already held (the Set*
// entries hold it) and the library already loaded: a plain lock is not
// reentrant, and taking it again here hung every memory-digest POST.
func syncMemoryLocked(l *Library, explicit bool) (*Result, error) {
	res := &Result{Changed: []string{}, Problems: []Problem{}}
	b := l.kept
	if b == nil {
		b = newBackups()
	}
	if len(l.Memory.Agents) == 0 || l.Memory.NoMemory {
		if !explicit {
			// the automatic write's protection (#5709): settings that read
			// empty on their own — an upgrade's reset, a library gone —
			// write nothing, for the parts out there may be the only copy
			// of the digest left. A take-back goes only when the user (or
			// a bundle they put in) asked for it, through MemoryTakeBack.
			// Applied alone is no undo: it also records ordinary writes.
			// Whether one was asked is MemoryUndo, and the shared sync
			// step (finishPendingUndo) settles what it still owes
			return res, nil
		}
		// a take-back the page wrote: with nothing to give anyone, magpie's
		// digest part comes out of every file it was written into, here and
		// now — found, dormant, or an agent only the record still names.
		// Shared files are settled by syncMemory's owner rule, and a write
		// that fails is said per agent in res.
		l.MemoryUndo = true // an undo was asked; it stands until all is out
		all := Targets()
		for _, t := range all {
			l.syncMemory(t, all, b, res, false)
		}
		// targets the walk didn't find (an agent since uninstalled whose
		// config still holds the part, a WSL distro asleep) — and targets
		// it found but couldn't write (a file turned into a folder, a
		// read refused) — go on a pending list kept beside the library:
		// the take-back is finished the next time they can be reached and
		// written, even though the settings then read empty (the
		// empty-list protection would otherwise hold the walk off for
		// ever). The list is the ledger: an entry only leaves it once its
		// write succeeded, and what is written down only once the ledger
		// write itself succeeded.
		seen := map[string]bool{}
		for _, t := range all {
			seen[t.Agent.ID] = true
		}
		pending, perr := readPendingUndo()
		if perr != nil {
			// the old ledger can't be read; the walk's own outcome decides
			// what the new one says
			pending = map[string]bool{}
			res.Problems = append(res.Problems, Problem{What: "memory",
				Error: "the pending memory take-backs couldn't be read: " + perr.Error()})
		}
		for _, t := range all {
			if !slices.ContainsFunc(res.Problems, func(p Problem) bool { return p.Agent == t.Agent.ID }) {
				delete(pending, t.Agent.ID) // found and written clean: done
				continue
			}
			// something failed on it this walk: while the record says
			// magpie's instructions part is still there, the take-back
			// stays owed and retryable; a part written clean (another
			// kind of problem, a skill's) is not owed any more
			if a := l.Applied[t.Agent.ID]; a != nil && a.Instructions {
				pending[t.Agent.ID] = true
			} else {
				delete(pending, t.Agent.ID)
			}
		}
		adds := map[string]bool{}
		for id, a := range l.Applied {
			if seen[id] || a == nil || !a.Instructions {
				continue
			}
			adds[id] = true
			pending[id] = true
			res.Problems = append(res.Problems, Problem{Agent: id, What: "instructions",
				Error: "the agent isn't on this machine now; its file still holds magpie's part, and it is taken out the next time the agent is here"})
		}
		ledgerErr := savePendingUndo(pending)
		if ledgerErr != nil {
			res.Problems = append(res.Problems, Problem{What: "memory",
				Error: "the take-backs owed couldn't be recorded: " + ledgerErr.Error()})
		}
		// the records of the agents ledgered stay standing: their part is
		// still in their files — nothing was written — and they are the
		// identity a lost or unreadable ledger is rebuilt from. A record
		// only clears when its take-back write is confirmed (syncMemory
		// clears it), so the ledger and the records agree on what is owed.
		// The intent stands while anything is owed: entries on the ledger,
		// its write failed, or a record still says magpie's part is in a
		// file the selection no longer names. All clean, it is done.
		owed := false
		for id, a := range l.Applied {
			if a != nil && a.Instructions && !l.memoryWanted(id) {
				owed = true
				break
			}
		}
		l.MemoryUndo = ledgerErr != nil || len(pending) > 0 || owed
		res.Backup = b.dir
		if b.dir != "" {
			pruneBackups()
		}
		return res, l.save()
	}
	all := Targets()
	for _, t := range all {
		l.syncMemory(t, all, b, res, true)
	}
	finishPendingUndo(l, all, b, res)
	// agents the selection no longer names that this walk didn't reach —
	// one unticked while offline, asleep in a WSL distro — go on the same
	// ledger the empty selection's undo keeps: their file still holds the
	// part, and the take-back goes the next time they can be written. A
	// record only clears when its write is confirmed, so a part taken out
	// here (the walk did reach the agent) leaves no entry behind.
	if pending, perr := readPendingUndo(); perr != nil {
		res.Problems = append(res.Problems, Problem{What: "memory",
			Error: "the pending memory take-backs couldn't be read: " + perr.Error()})
	} else {
		added := false
		for id, a := range l.Applied {
			if a == nil || !a.Instructions || l.memoryWanted(id) || pending[id] {
				continue
			}
			pending[id] = true
			added = true
			if slices.ContainsFunc(all, func(t *Target) bool { return t.Agent.ID == id }) {
				continue // enumerated: its walk already said what happened
			}
			res.Problems = append(res.Problems, Problem{Agent: id, What: "instructions",
				Error: "the agent isn't on this machine now; its file still holds magpie's part, and it is taken out the next time the agent is here"})
		}
		if added {
			l.MemoryUndo = true
		}
		if err := savePendingUndo(pending); err != nil {
			res.Problems = append(res.Problems, Problem{What: "memory",
				Error: "the pending memory take-backs couldn't be recorded: " + err.Error()})
		}
	}
	res.Backup = b.dir
	if b.dir != "" {
		pruneBackups()
	}
	return res, l.save()
}

// pendingUndoPath is where the take-backs owed to agents that weren't on
// the machine wait, beside the library.
func pendingUndoPath() string { return filepath.Join(Dir(), "memory-pending-undo.json") }

func readPendingUndo() (map[string]bool, error) {
	pending := map[string]bool{}
	b, err := os.ReadFile(pendingUndoPath())
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return pending, nil
		}
		return pending, err
	}
	var ids []string
	if err := json.Unmarshal(b, &ids); err != nil {
		return pending, err
	}
	for _, id := range ids {
		pending[id] = true
	}
	return pending, nil
}

func savePendingUndo(pending map[string]bool) error {
	if len(pending) == 0 {
		if err := os.Remove(pendingUndoPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	ids := make([]string, 0, len(pending))
	for id := range pending {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	b, err := json.MarshalIndent(ids, "", "  ")
	if err != nil {
		return err
	}
	return edit.WriteAtomic(pendingUndoPath(), append(b, '\n'))
}

// finishPendingUndo completes the take-backs an explicit undo asked for
// and couldn't finish — agents that weren't on the machine then, or whose
// file couldn't be written, or a ledger that couldn't be recorded. What
// is owed comes from the ledger, and, when that is empty or unreadable,
// from the records — but only while MemoryUndo says an undo was asked
// here: Applied also records ordinary writes, and settings that read
// empty on their own are protected, not taken for an undo (#5709). Each
// agent now reachable is written with auto off (the empty-list protection
// doesn't hold a take-back owed), and leaves the list when its file was
// written. One still missing, or one whose write failed, stays for the
// next sync. The take-back writes are judged in a result of their own, so
// a skill's problem from the walk before doesn't read as this write's
// failure; only the agents actually written ride back in Changed, and
// every problem in the result. The intent is cleared once nothing is owed
// any more.
func finishPendingUndo(l *Library, all []*Target, b *backups, res *Result) {
	pending, perr := readPendingUndo()
	if perr != nil {
		// the ledger can't be read: what is owed the records say — but
		// only an undo asked here looks at them — and the error is said,
		// for the state can't be proved settled this round. The save at
		// the end rewrites the ledger, so a corrupt file heals here too.
		res.Problems = append(res.Problems, Problem{What: "memory",
			Error: "the pending memory take-backs couldn't be read: " + perr.Error()})
		pending = map[string]bool{}
		if l.MemoryUndo {
			for id, a := range l.Applied {
				if a != nil && a.Instructions && !l.memoryWanted(id) {
					pending[id] = true
				}
			}
		}
	} else if len(pending) == 0 {
		if !l.MemoryUndo {
			return
		}
		// an undo was asked and the ledger is empty: whether anything is
		// still owed the records say — a ledger write that failed earlier
		// left them standing. An agent the selection names again is to
		// have the digest; its record owes no take-back.
		for id, a := range l.Applied {
			if a != nil && a.Instructions && !l.memoryWanted(id) {
				pending[id] = true
			}
		}
		if len(pending) == 0 {
			l.MemoryUndo = false // nothing owed: the undo is done
			return
		}
	}
	sub := &Result{Changed: []string{}, Problems: []Problem{}}
	left := map[string]bool{}
	for id := range pending {
		t := slices.IndexFunc(all, func(t *Target) bool { return t.Agent.ID == id })
		if t < 0 {
			left[id] = true // still not here
			continue
		}
		l.syncMemory(all[t], all, b, sub, false)
		if slices.ContainsFunc(sub.Problems, func(p Problem) bool { return p.Agent == id }) {
			left[id] = true // its write failed: still owed
		}
	}
	res.Problems = append(res.Problems, sub.Problems...)
	for _, id := range sub.Changed {
		res.changed(id) // only what was actually written
	}
	if err := savePendingUndo(left); err != nil {
		res.Problems = append(res.Problems, Problem{What: "memory",
			Error: "the pending memory take-backs couldn't be recorded: " + err.Error()})
		return
	}
	// the intent stands while anything is owed; all clean, it is done
	if len(left) == 0 {
		owed := false
		for id, a := range l.Applied {
			if a != nil && a.Instructions && !l.memoryWanted(id) {
				owed = true
				break
			}
		}
		l.MemoryUndo = owed
	}
}

// memoryWanted is whether the digest selection still names id: an agent
// the user ticked again is to have the digest, and its record is no
// take-back owed.
func (l *Library) memoryWanted(id string) bool {
	return !l.Memory.NoMemory && slices.Contains(l.Memory.Agents, id)
}

// MemoryInInstructions is whether the agents ticked for memory are given
// the digest, and those agents.
func MemoryInInstructions() (bool, []string, error) {
	mu.Lock()
	defer mu.Unlock()
	l, err := load()
	if err != nil {
		return false, nil, err
	}
	return !l.Memory.NoMemory, append([]string{}, l.Memory.Agents...), nil
}

// SetMemoryInInstructions gives the agents ticked for memory the digest,
// or takes it out of them, at once.
func SetMemoryInInstructions(on bool) (*Result, error) {
	mu.Lock()
	defer mu.Unlock()
	l, err := load()
	if err != nil {
		return nil, err
	}
	l.Memory.NoMemory = !on
	if err := l.save(); err != nil {
		return nil, err
	}
	return syncMemoryLocked(l, true)
}

// SetMemoryDigestAgents sets which agents the digest is written to, and
// writes them again at once: the ones taken off lose it, the ones added
// get it.
func SetMemoryDigestAgents(agents []string) (*Result, error) {
	mu.Lock()
	defer mu.Unlock()
	l, err := load()
	if err != nil {
		return nil, err
	}
	l.Memory.Agents = cleanedAgents(agents)
	if err := l.save(); err != nil {
		return nil, err
	}
	return syncMemoryLocked(l, true)
}

// cleanedAgents is agents trimmed, once each, in order.
func cleanedAgents(agents []string) []string {
	out := []string{}
	for _, a := range agents {
		if a = strings.TrimSpace(a); a != "" && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

// split takes a file apart: what is before magpie's part, magpie's part,
// and what is after it; ok says there was one.
func split(file string) (before, block, after string, ok bool) {
	i := strings.Index(file, blockBegin)
	if i < 0 {
		return file, "", "", false
	}
	rest := file[i+len(blockBegin):]
	j := strings.Index(rest, blockEnd)
	if j < 0 {
		return file, "", "", false
	}
	return file[:i], strings.TrimSpace(rest[:j]), rest[j+len(blockEnd):], true
}

// own is the file without magpie's part: the user's own instructions.
// Every part goes, and an end line left over: a part written into itself
// (#2349) holds others, each ended after the first end.
func own(file string) string {
	for {
		before, _, after, ok := split(file)
		if !ok {
			break
		}
		file = strings.TrimSpace(before) + "\n\n" + strings.TrimSpace(after)
	}
	if strings.Contains(file, blockEnd) {
		lines := strings.Split(file, "\n")
		lines = slices.DeleteFunc(lines, func(s string) bool { return strings.TrimSpace(s) == blockEnd })
		file = strings.Join(lines, "\n")
		if strings.Contains(file, "\n\n\n") {
			var b strings.Builder
			b.Grow(len(file))
			run := 0
			for i := range len(file) {
				if file[i] == '\n' {
					run++
					if run <= 2 {
						b.WriteByte('\n')
					}
				} else {
					run = 0
					b.WriteByte(file[i])
				}
			}
			file = b.String()
		}
	}
	return strings.TrimSpace(file)
}

// markersOut is text with magpie's own begin and end lines made inert, so
// they can't end its part early. The part holds memory's digest, which an
// agent, a remote Memory key or a distilled conversation writes: an end
// line in a memory left the text after it outside magpie's part, read as
// the user's own instructions, kept after the memory was forgotten, and
// written again after it on every sync.
func markersOut(text string) string {
	return strings.ReplaceAll(text, "<!-- magpie:", "<!-- magpie :")
}

// withBlock is the file with magpie's part set to text, or taken out for "".
// A new part goes after what the user has written.
func withBlock(file, text string) string {
	file = strings.ReplaceAll(file, "\r\n", "\n")
	before, _, after, ok := split(file)
	before, after = strings.TrimRight(before, "\n"), strings.TrimLeft(after, "\n")
	block := ""
	if text != "" {
		block = blockBegin + "\n" + markersOut(text) + "\n" + blockEnd
	}
	if !ok {
		before, after = strings.TrimRight(file, "\n"), ""
	}
	var parts []string
	for _, p := range []string{before, block, strings.TrimRight(after, "\n")} {
		if strings.TrimSpace(p) != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "\n\n") + "\n"
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:8])
}

// unreadable is the error reading a file of the library's gives, nil when
// it reads or isn't there at all.
func unreadable(p string) error {
	if _, err := os.ReadFile(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// syncMemory writes the agent's part — the memory digest — as the memory
// settings have it. A part the user edited in the file is left alone
// until the digest for that agent changes; then it is replaced, the file
// kept aside first. An automatic write (auto: a sync, at a start or
// beside a change) that finds nothing to give leaves a part where it is,
// and says so: memory settings reading empty have lost their agents, not
// revoked them, and the parts out there are then the only copy of the
// digest left (#5709, where a start-up apply with an empty Library wiped
// nine agents' files). It is a write of the page — a take-back, made with
// the settings as the user left them — that takes a part out. A file
// other agents in all read too is written for the one of them switched on
// (instrOwner), never emptied by another switched off.
func (l *Library) syncMemory(t *Target, all []*Target, b *backups, res *Result, auto bool) {
	if res.unreached(t) {
		return
	}
	if t.Instructions == "" {
		return
	}
	id := t.Agent.ID
	former := l.formerOurs(t, all)
	if len(former) > 0 && !(auto && l.memoryLost()) {
		// magpie's part in a file an older magpie wrote it into goes once
		// this one is written (instr_former.go); not while the library
		// reads empty, when that part may be the only copy left (#5709)
		before := len(res.Problems)
		defer func() {
			if !slices.ContainsFunc(res.Problems[before:], func(p Problem) bool { return p.Agent == id }) && l.formerDone(t, all) {
				leaveFormer(id, former, b, res)
			}
		}()
	} else {
		former = nil
	}
	a := l.applied(id)
	if o := l.instrOwner(t, all); o != "" && o != id {
		// the file is the part of another agent that reads it, switched
		// on: Antigravity's app, switched off, took agy's part out of
		// the file they both read, as soon as agy's was written
		// (vizmoe42 on X)
		a.Instructions, a.InstrHash = false, ""
		return
	}
	if slices.Contains(l.Memory.Agents, id) && !l.Memory.NoMemory {
		if _, err := memory.Digest(memoryAgent(id)); err != nil {
			res.fail(id, "instructions", fmt.Errorf("memory: %w", err))
			return
		}
	}
	want := ""
	if slices.Contains(l.Memory.Agents, id) {
		want = l.memoryDigest(id)
	}
	raw, err := instrRead(t)
	if err != nil {
		res.fail(id, "instructions", err)
		return
	}
	file := string(raw)
	if t.Identity && want != "" && own(strings.ReplaceAll(file, "\r\n", "\n")) == "" {
		// the agent reads a file with any text in it instead of its own
		// identity, and seeds that identity only into a missing one: magpie's
		// part alone would take it away for good (Hermes's SOUL.md, #7551),
		// so it waits for the agent's file, and a part there goes out
		want = ""
	}
	_, have, _, ok := split(file)
	if want == "" && !ok {
		a.Instructions, a.InstrHash = false, ""
		return
	}
	if ok && have == want {
		a.Instructions, a.InstrHash = want != "", hash(want)
		return
	}
	if auto && want == "" && ok && l.memoryLost() {
		// An apply with nothing to give takes no part out (#5709): the
		// memory settings lost (no agent ticked, or the library's file
		// itself gone) reads empty to every agent at once, and the parts
		// out there are then the only copy of the digest there is. A
		// take-back the page writes is another thing: that goes out.
		red := ""
		if a.InstrHash == hash("") {
			red = "; the last write on record hashes empty, a library reset under the agents"
		}
		log.Printf("library: %s: nothing to write, %s still holds magpie's part%s: left alone", id, t.Instructions, red)
		return
	}
	if ok && want != "" && a.InstrHash != "" && hash(have) != a.InstrHash && hash(want) == a.InstrHash {
		return // edited in the file since, and the library hasn't changed for it
	}
	next := withBlock(file, want)
	if err := b.keep(id, t.Instructions); err != nil {
		res.fail(id, "instructions", err)
		return
	}
	if strings.TrimSpace(next) == "" && len(raw) > 0 && own(file) == "" {
		// an identity file of magpie's part alone goes whole, so the
		// agent seeds its own identity into it again (#7551)
		if auto && !t.Identity {
			// an apply never takes a whole file away (#5709): what it
			// empties it empties in place, the file staying for the
			// agent that reads it
			err = instrEmpty(t)
		} else {
			err = instrSave(t, "")
		}
	} else if next != "" {
		err = instrSave(t, next)
	}
	if err != nil {
		res.fail(id, "instructions", err)
		return
	}
	a.Instructions, a.InstrHash = want != "", hash(want)
	res.changed(id)
}

// memoryLost says whether the memory settings have nothing to give
// anyone: no agent ticked, or library.json itself unreadable. To an
// automatic write that is settings that lost them, as an upgrade's reset
// leaves one, not a take-back the user asked for (#5709).
func (l *Library) memoryLost() bool {
	return len(l.Memory.Agents) == 0 || unreadable(path()) != nil
}

// instrOwner is the agent whose part the file t's instructions are in
// holds when it is also the file of other agents in all: the first of
// them switched on, "" when none is. Antigravity's app, agy and Gemini
// CLI all read ~/.gemini/GEMINI.md; one switched off takes nothing out of the
// file the other is switched on for. A file is the same one through a
// link too (instrFile): ~/.claude/CLAUDE.md and ~/.codex/AGENTS.md linked
// to one ~/.agents/AGENTS.md had Codex, switched on, write its part and
// Claude Code, switched off, take it out in the same sync, so the file
// Codex reads was empty (孙笑川 on Discord).
func (l *Library) instrOwner(t *Target, all []*Target) string {
	p := l.instrFile(t.Instructions)
	for _, o := range all {
		if o.Instructions != "" && o.Field == t.Field && slices.Contains(l.Memory.Agents, o.Agent.ID) && l.instrFile(o.Instructions) == p {
			return o.Agent.ID
		}
	}
	return ""
}

// instrFile is a key of the file an instructions path is, the same for
// every path that reaches it: a link to it, a hard link, or a link to a
// file not made yet. Looked up once a change, as every
// agent's owner is asked for in each sync; an agent's file in WSL is a
// round trip to the distro.
func (l *Library) instrFile(p string) string {
	p = filepath.Clean(p)
	if k, ok := l.instrFiles[p]; ok {
		return k
	}
	if l.instrFiles == nil {
		l.instrFiles = map[string]string{}
	}
	// links followed, a link to a file not there yet too, so a key found
	// before a write made the file is the one found after it
	r, err := edit.Target(p)
	if err != nil {
		r = p
	}
	k := realBelow(r)
	if st, err := os.Stat(p); err == nil {
		i := slices.IndexFunc(l.instrStats, func(s instrStat) bool { return os.SameFile(s.info, st) })
		if i >= 0 {
			k = l.instrStats[i].key // a hard link
		} else {
			l.instrStats = append(l.instrStats, instrStat{st, k})
		}
	}
	l.instrFiles[p] = k
	return k
}

// instrStat is a file instrFile found there, and its key.
type instrStat struct {
	info os.FileInfo
	key  string
}

// migrateMemory is b with a library saved before the shared instruction
// sets were deleted reading as if it had said its memory settings under
// the new key: Instructions.Agents and NoMemory move from
// "instructions" to "memory", when "memory" says nothing yet. The sets'
// own fields are dropped with the key.
func migrateMemory(b []byte) []byte {
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil {
		return b
	}
	if _, ok := m["memory"]; ok {
		return b
	}
	var old struct {
		Agents   []string `json:"agents"`
		NoMemory bool     `json:"noMemory"`
	}
	if raw, ok := m["instructions"]; !ok || json.Unmarshal(raw, &old) != nil {
		return b
	}
	mem := MemorySettings{Agents: old.Agents, NoMemory: old.NoMemory}
	nb, err := json.Marshal(mem)
	if err != nil {
		return b
	}
	m["memory"] = nb
	out, err := json.Marshal(m)
	if err != nil {
		return b
	}
	return out
}

// instrPlan is what syncMemory writes for one agent: with the shared
// instruction sets gone, its part is the memory digest alone.
type instrPlan struct {
	part string
}

// plan is the part magpie writes for agent now: the digest, when the
// agent is ticked for memory.
func (l *Library) plan(agent string, all []*Target) instrPlan {
	if !slices.Contains(l.Memory.Agents, agent) {
		return instrPlan{}
	}
	return instrPlan{part: l.memoryDigest(agent)}
}
