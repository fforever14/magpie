package library

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/memory"
)

// The digest goes into the agents ticked for it, and only those. It is
// read from memory's published digest (memory.Digest), so a memory saved
// but not published is not in the file yet.
func TestMemoryDigestInInstructions(t *testing.T) {
	h := sandbox(t)
	codex := filepath.Join(h, ".codex/AGENTS.md")
	claude := filepath.Join(h, ".claude/CLAUDE.md")
	if res, err := PublishMemory(true); err != nil || res != nil {
		t.Fatalf("nothing kept, but published: %+v %v", res, err)
	}
	if _, err := os.Stat(memory.Dir()); err == nil {
		t.Fatal("a due publish with nothing kept wrote memory")
	}

	ok(t)(SetMemoryDigest("Answer in Chinese.", []string{"codex"}))
	s := read(t, codex)
	if !strings.Contains(s, "Answer in Chinese.") || !strings.Contains(s, "## Memory") {
		t.Fatalf("codex's instructions lack the digest:\n%s", s)
	}
	if strings.Contains(read(t, claude), "Answer in Chinese.") {
		t.Fatalf("claude isn't ticked, but was given memory:\n%s", read(t, claude))
	}

	// memory unreadable: a sync says why and leaves the part as it was
	meta := filepath.Join(memory.Dir(), "meta.json")
	if err := os.WriteFile(meta, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	os.Remove(meta + ".bak")
	res, err := Sync()
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, codex); got != s {
		t.Fatalf("unreadable memory changed the part:\n%s", got)
	}
	if len(res.Problems) == 0 {
		t.Errorf("unreadable memory wasn't said: %+v", res)
	}
	if err := os.RemoveAll(memory.Dir()); err != nil {
		t.Fatal(err)
	}

	// readable again: the part is back, then NoMemory takes it out
	ok(t)(SetMemoryDigest("Answer in Chinese.", []string{"codex"}))
	if got := read(t, codex); !strings.Contains(got, "## Memory") {
		t.Fatalf("memory readable again, but no digest:\n%s", got)
	}
	ok(t)(SetMemoryInInstructions(false))
	if got := read(t, codex); strings.Contains(got, "## Memory") {
		t.Fatalf("NoMemory left the digest:\n%s", got)
	}
}

func TestMemoryDigestOmitWhyInInstructions(t *testing.T) {
	h := sandbox(t)
	text, kind, scope, why := "Use pnpm, never npm.", memory.Rule, memory.Global, "lockfile stays consistent"
	if _, _, err := memory.Save(memory.Input{Text: &text, Kind: &kind, Scope: &scope, Why: &why}, memory.FromUser, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := memory.Publish(); err != nil {
		t.Fatal(err)
	}
	ok(t)(SetMemoryDigestAgents([]string{"claude", "codex"}))
	files := []string{filepath.Join(h, ".claude/CLAUDE.md"), filepath.Join(h, ".codex/AGENTS.md")}
	for _, f := range files {
		if got := read(t, f); !strings.Contains(got, "(why: lockfile stays consistent)") {
			t.Fatalf("%s missing default why suffix:\n%s", f, got)
		}
	}
	if r, err := SetMemoryDigestOmitWhy(true); err != nil || r == nil || len(r.Problems) > 0 {
		t.Fatalf("omit true: the instructions weren't written again: %+v, %v", r, err)
	}
	for _, f := range files {
		got := read(t, f)
		if !strings.Contains(got, "Use pnpm, never npm.") || strings.Contains(got, "(why:") {
			t.Fatalf("%s should keep entry and omit (why:):\n%s", f, got)
		}
	}
	if r, err := SetMemoryDigestOmitWhy(false); err != nil || r == nil || len(r.Problems) > 0 {
		t.Fatalf("omit false: the instructions weren't written again: %+v, %v", r, err)
	}
	for _, f := range files {
		if got := read(t, f); !strings.Contains(got, "(why: lockfile stays consistent)") {
			t.Fatalf("%s did not restore why suffix:\n%s", f, got)
		}
	}
}

// detectOnly installs detectAgents returning only the named agents, and
// returns a function restoring the real detection. An agent left out is
// off this machine to the library: its files stay, its target is not
// walked, and a take-back owed to it is recorded for when it returns.
func detectOnly(t *testing.T, keep ...string) (restore func()) {
	t.Helper()
	orig := detectAgents
	detectAgents = func() []*agent.Agent {
		var out []*agent.Agent
		for _, a := range orig() {
			if slices.Contains(keep, a.ID) {
				out = append(out, a)
			}
		}
		return out
	}
	return func() { detectAgents = orig }
}

// Global revoke takes magpie's digest part out of every file that holds
// it, keeping the user's own text, and leaves no pending take-back.
func TestMemoryTakeBackClearsEveryDigest(t *testing.T) {
	h := sandbox(t)
	codex := filepath.Join(h, ".codex/AGENTS.md")
	claude := filepath.Join(h, ".claude/CLAUDE.md")
	write(t, codex, "Codex's own note.\n")
	write(t, claude, "Claude's own note.\n")
	ok(t)(SetMemoryDigest("Keep this summary.", []string{"claude", "codex"}))
	for _, f := range []string{codex, claude} {
		if !strings.Contains(read(t, f), blockBegin) {
			t.Fatalf("%s lacks the digest after writing:\n%s", f, read(t, f))
		}
	}
	ok(t)(SetMemoryDigestAgents([]string{}))
	for _, f := range []string{codex, claude} {
		got := read(t, f)
		if strings.Contains(got, blockBegin) || strings.Contains(got, "Keep this summary.") {
			t.Fatalf("%s still holds the digest:\n%s", f, got)
		}
	}
	if !strings.Contains(read(t, codex), "Codex's own note.") || !strings.Contains(read(t, claude), "Claude's own note.") {
		t.Fatal("the user's own text was lost")
	}
	if p, err := readPendingUndo(); err != nil || len(p) != 0 {
		t.Fatalf("pending after an online revoke: %v %v", p, err)
	}
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if l.MemoryUndo {
		t.Fatal("MemoryUndo stands after every digest was taken back")
	}
}

// Unticking an offline agent records the take-back owed to it: a problem
// now, a pending entry, and no loss of its file. When it returns, a full
// Sync finishes it and keeps its own text.
func TestMemoryPartialRevokeRecordsOfflineAgent(t *testing.T) {
	h := sandbox(t)
	codex := filepath.Join(h, ".codex/AGENTS.md")
	claude := filepath.Join(h, ".claude/CLAUDE.md")
	write(t, codex, "Codex's own note.\n")
	ok(t)(SetMemoryDigest("Shared digest.", []string{"claude", "codex"}))
	before := read(t, codex)

	restore := detectOnly(t, "claude")
	defer restore()
	res, err := SetMemoryDigestAgents([]string{"claude"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(res.Problems, func(p Problem) bool { return p.Agent == "codex" && p.What == "instructions" }) {
		t.Fatalf("the offline agent's problem wasn't reported: %+v", res.Problems)
	}
	if p, perr := readPendingUndo(); perr != nil || !p["codex"] {
		t.Fatalf("offline agent not on the pending ledger: %v %v", p, perr)
	}
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if !l.MemoryUndo {
		t.Fatal("MemoryUndo not set while a take-back is owed")
	}
	if read(t, codex) != before || !strings.Contains(read(t, codex), blockBegin) {
		t.Fatalf("the offline file changed before the agent came back:\n%s", read(t, codex))
	}
	if !strings.Contains(read(t, claude), blockBegin) {
		t.Fatal("the kept agent lost its digest")
	}

	restore()
	res, err = Sync()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Problems) != 0 {
		t.Fatalf("sync problems: %+v", res.Problems)
	}
	if !slices.Contains(res.Changed, "codex") {
		t.Fatalf("the returning agent wasn't written: %+v", res.Changed)
	}
	got := read(t, codex)
	if strings.Contains(got, blockBegin) || strings.Contains(got, "Shared digest.") {
		t.Fatalf("returning agent still holds the revoked digest:\n%s", got)
	}
	if !strings.Contains(got, "Codex's own note.") {
		t.Fatalf("returning agent's own text was lost:\n%s", got)
	}
	if p, perr := readPendingUndo(); perr != nil || len(p) != 0 {
		t.Fatalf("pending not cleared after the retry: %v %v", p, perr)
	}
	l, err = load()
	if err != nil {
		t.Fatal(err)
	}
	if l.MemoryUndo {
		t.Fatal("MemoryUndo stands after the pending take-back finished")
	}
	if !strings.Contains(read(t, claude), blockBegin) {
		t.Fatal("the kept agent lost its digest on sync")
	}
}

// With two agents owed a take-back, re-authorizing one and bringing it
// online settles its own status problem; the other's stays until its
// digest is actually removed.
func TestMemoryUnsettledFiltersPerAgentAfterReauthorize(t *testing.T) {
	h := sandbox(t)
	codex := filepath.Join(h, ".codex/AGENTS.md")
	claude := filepath.Join(h, ".claude/CLAUDE.md")
	write(t, codex, "Codex's own note.\n")
	write(t, claude, "Claude's own note.\n")
	ok(t)(SetMemoryDigest("Shared digest.", []string{"claude", "codex"}))

	restoreNone := detectOnly(t)
	res, err := SetMemoryDigestAgents([]string{})
	if err != nil {
		t.Fatal(err)
	}
	probs := res.Problems
	for _, id := range []string{"claude", "codex"} {
		if !slices.ContainsFunc(probs, func(p Problem) bool { return p.Agent == id && p.What == "instructions" }) {
			t.Fatalf("%s's offline take-back wasn't reported: %+v", id, probs)
		}
	}
	if got := Unsettled(probs); len(got) < 2 {
		t.Fatalf("both owed agents should keep their problem: %+v", got)
	}

	// Codex comes back and is ticked again: its digest is kept/written,
	// its pending take-back finished, Claude's still owed.
	restoreNone()
	restoreClaude := detectOnly(t, "codex")
	defer restoreClaude()
	if _, err := SetMemoryDigestAgents([]string{"codex"}); err != nil {
		t.Fatal(err)
	}
	if p, perr := readPendingUndo(); perr != nil || !p["claude"] || p["codex"] {
		t.Fatalf("pending after Codex re-authorized should be Claude only: %v %v", p, perr)
	}
	if !strings.Contains(read(t, codex), blockBegin) {
		t.Fatalf("Codex should have its digest after re-authorizing:\n%s", read(t, codex))
	}
	left := Unsettled(probs)
	if slices.ContainsFunc(left, func(p Problem) bool { return p.Agent == "codex" }) {
		t.Fatalf("Codex's old problem stayed after it was re-authorized and online: %+v", left)
	}
	if !slices.ContainsFunc(left, func(p Problem) bool { return p.Agent == "claude" && p.What == "instructions" }) {
		t.Fatalf("Claude's owed problem was dropped: %+v", left)
	}
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if !l.MemoryUndo {
		t.Fatal("MemoryUndo cleared while Claude still owes a take-back")
	}

	restoreClaude()
	res, err = Sync()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Problems) != 0 {
		t.Fatalf("sync problems: %+v", res.Problems)
	}
	got := read(t, claude)
	if strings.Contains(got, blockBegin) || !strings.Contains(got, "Claude's own note.") {
		t.Fatalf("Claude's digest not taken back or own note lost:\n%s", got)
	}
	if p, perr := readPendingUndo(); perr != nil || len(p) != 0 {
		t.Fatalf("pending after all agents back: %v %v", p, perr)
	}
	if got := Unsettled(probs); len(got) != 0 {
		t.Fatalf("problems stayed after the take-back finished: %+v", got)
	}
}

// Settings that read empty on their own do not revoke a digest already
// written: automatic publishing with no agents ticked leaves the parts
// alone, while the explicit take-back removes them.
func TestEmptyMemorySettingsDoNotRevokeOnAutoPublish(t *testing.T) {
	h := sandbox(t)
	codex := filepath.Join(h, ".codex/AGENTS.md")
	write(t, codex, "Codex's own note.\n")
	ok(t)(SetMemoryDigest("Keep this summary.", []string{"codex"}))
	before := read(t, codex)

	// lose the selection without asking to take anything back
	mu.Lock()
	l, err := load()
	if err != nil {
		mu.Unlock()
		t.Fatal(err)
	}
	l.Memory.Agents = nil
	if err := l.save(); err != nil {
		mu.Unlock()
		t.Fatal(err)
	}
	mu.Unlock()

	newText := "A new summary."
	if _, _, err := memory.Save(memory.Input{Text: &newText}, memory.FromUser, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishMemory(false); err != nil {
		t.Fatal(err)
	}
	if got := read(t, codex); got != before {
		t.Fatalf("automatic publishing with empty settings changed the part:\n%s", got)
	}
	if p, perr := readPendingUndo(); perr != nil || len(p) != 0 {
		t.Fatalf("an automatic publish recorded a take-back: %v %v", p, perr)
	}
	l, err = load()
	if err != nil {
		t.Fatal(err)
	}
	if l.MemoryUndo {
		t.Fatal("an automatic publish marked an undo")
	}

	// the explicit take-back still clears it even with no one ticked
	ok(t)(MemoryTakeBack())
	if got := read(t, codex); strings.Contains(got, blockBegin) || !strings.Contains(got, "Codex's own note.") {
		t.Fatalf("explicit take-back with empty settings:\n%s", got)
	}
}

// A corrupt pending ledger is healed from the records when an undo was
// asked, the returned problem says why, and the next sync is clean.
func TestMemoryPendingLedgerCorruptHealsFromRecords(t *testing.T) {
	h := sandbox(t)
	codex := filepath.Join(h, ".codex/AGENTS.md")
	write(t, codex, "Codex's own note.\n")
	ok(t)(SetMemoryDigest("Shared digest.", []string{"codex"}))

	restoreNone := detectOnly(t)
	if _, err := SetMemoryDigestAgents([]string{}); err != nil {
		t.Fatal(err)
	}
	restoreNone()
	if err := os.WriteFile(pendingUndoPath(), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := Sync()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(res.Problems, func(p Problem) bool { return p.What == "memory" }) {
		t.Fatalf("the unreadable pending ledger wasn't reported: %+v", res.Problems)
	}
	got := read(t, codex)
	if strings.Contains(got, blockBegin) || !strings.Contains(got, "Codex's own note.") {
		t.Fatalf("corrupt ledger prevented the recorded take-back:\n%s", got)
	}
	if p, perr := readPendingUndo(); perr != nil || len(p) != 0 {
		t.Fatalf("ledger not healed: %v %v", p, perr)
	}
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if l.MemoryUndo {
		t.Fatal("MemoryUndo stands after healing and clearing")
	}
	if res, err := Sync(); err != nil || len(res.Problems) != 0 {
		t.Fatalf("next sync not clean: %+v %v", res, err)
	}
}
