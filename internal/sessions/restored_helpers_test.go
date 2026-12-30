package sessions

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/agentenv"
	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/filelock"
	"github.com/yetone/magpie/internal/settings"
)

var callT0 = time.Date(2026, 9, 20, 10, 0, 0, 0, time.UTC)

// callDirs are the folders a test's calls are read from.
type callDirs struct{ claude, codex, desktop string }

func setupCalls(t testing.TB) callDirs {
	t.Helper()
	dir := t.TempDir()
	d := callDirs{filepath.Join(dir, "claude"), filepath.Join(dir, "codex"), filepath.Join(dir, "desktop")}
	for _, k := range agentenv.Vars {
		t.Setenv(k, "")
	}
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	// the calls of a file a test removes are kept in the config folder
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("CLAUDE_CONFIG_DIR", d.claude)
	t.Setenv("CODEX_HOME", d.codex)

	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("USERPROFILE", filepath.Join(dir, "home"))
	callDesktopDirs = func() []string { return []string{d.desktop} }
	Reset()
	t.Cleanup(func() { callDesktopDirs = desktopDataDirs; Reset() })
	return d
}

func writeLines(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func stamp(sec int) string {
	return callT0.Add(time.Duration(sec) * time.Second).Format("2006-01-02T15:04:05.000Z")
}

func claudeMsg(id, model string, in, out, cr, cw, sec int) string {
	return fmt.Sprintf(`{"parentUuid":"p","isSidechain":false,"type":"assistant","uuid":"u-%s-%d","timestamp":"%s","message":{"id":"%s","role":"assistant","model":"%s","content":[{"type":"text","text":"hi"}],"usage":{"input_tokens":%d,"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d,"cache_creation":{"ephemeral_5m_input_tokens":%d,"ephemeral_1h_input_tokens":0},"output_tokens":%d}},"requestId":"req_%s","sessionId":"sess1","cwd":"/work/app","entrypoint":"cli"}`,
		id, sec, stamp(sec), id, model, in, cw, cr, cw, out, id)
}

func cxTurnLines(sec int, turn, model, effort string) []string {
	return []string{
		fmt.Sprintf(`{"timestamp":"%s","type":"event_msg","payload":{"type":"task_started","turn_id":"%s","model_context_window":258400}}`, stamp(sec), turn),
		fmt.Sprintf(`{"timestamp":"%s","type":"turn_context","payload":{"turn_id":"%s","cwd":"/work/it","model":"%s","effort":"%s"}}`, stamp(sec), turn, model, effort),
	}
}

func tokenCountLine(sec int, total, last string) string {
	info := `null`
	if total != "" {
		info = fmt.Sprintf(`{"total_token_usage":%s,"last_token_usage":%s}`, total, last)
	}
	return fmt.Sprintf(`{"timestamp":"%s","type":"event_msg","payload":{"type":"token_count","info":%s,"rate_limits":{}}}`, stamp(sec), info)
}

func cxUse(in, cached, write, out, reasoning int) string {
	return fmt.Sprintf(`{"input_tokens":%d,"cached_input_tokens":%d,"cache_write_input_tokens":%d,"output_tokens":%d,"reasoning_output_tokens":%d,"total_tokens":%d}`,
		in, cached, write, out, reasoning, in+out)
}

func cxDoneLine(sec int, turn string, ms, first int) string {
	return fmt.Sprintf(`{"timestamp":"%s","type":"event_msg","payload":{"type":"task_complete","turn_id":"%s","duration_ms":%d,"time_to_first_token_ms":%d}}`, stamp(sec), turn, ms, first)
}

func manageSetup(t *testing.T) (claude, codex string) {
	claude, codex = setup(t)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	old := time.Now().Add(-24 * time.Hour)
	for _, root := range []string{claude, codex} {
		filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err == nil {
				os.Chtimes(p, old, old)
			}
			return nil
		})
	}
	return
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) (claude, codex string) {
	dir := t.TempDir()
	claude, codex = filepath.Join(dir, "claude"), filepath.Join(dir, "codex")
	copyTree(t, "testdata/claude", claude)
	copyTree(t, "testdata/codex", codex)
	for _, env := range agentenv.Vars {
		t.Setenv(env, "")
	}
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	t.Setenv("CODEX_HOME", codex)
	t.Setenv("HERMES_HOME", filepath.Join(dir, "hermes"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	// OpenCode and Pi keep nothing here unless a test puts it there
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(dir, "pi"))
	// Cursor's CLI keeps its chats under $XDG_CONFIG_HOME/cursor when set
	t.Setenv("XDG_CONFIG_HOME", "")
	// ZCode, dsh, Cline, Qoder, Grok Build, WorkBuddy and omp keep theirs in
	// the home folder: never the real one's
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("USERPROFILE", filepath.Join(dir, "home"))
	// Alma keeps its chats in the user's config folder: %APPDATA% on Windows
	t.Setenv("APPDATA", filepath.Join(dir, "appdata"))
	PriceOf = func(_ settings.Settings, m string) (catalog.Price, bool) {
		switch m {
		case "claude-opus-5-5":
			return catalog.Price{Input: 4, Output: 20, CacheRead: 0.2, CacheWrite: 5}, true
		case "gpt-6-astra":
			return catalog.Price{Input: 10, Output: 50, CacheRead: 1}, true
		}
		return catalog.Price{}, false
	}
	t.Cleanup(func() { PriceOf = priceOf; Reset() })
	Reset()
	return
}

func emptyShelf[T any](s *shelf[T]) {
	for {
		if _, ok := s.take(nil); !ok {
			return
		}
	}
}

// forgetSettled lets a test settle the read choice again in a new HOME.
func forgetSettled() {
	settled.Lock()
	settled.r, settled.done = nil, false
	settled.Unlock()
}

func allocated(n int, fn func()) uint64 {
	fn()
	least := ^uint64(0)
	for i := 0; i < n; i++ {
		var a, b runtime.MemStats
		runtime.ReadMemStats(&a)
		fn()
		runtime.ReadMemStats(&b)
		least = min(least, b.TotalAlloc-a.TotalAlloc)
	}
	return least
}

func threadProvider(t *testing.T, db, id string) (provider, title string, archived int) {
	t.Helper()
	d, err := sql.Open("sqlite", db)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.QueryRow(`SELECT model_provider, title, archived FROM threads WHERE id = ?`, id).Scan(&provider, &title, &archived); err != nil {
		t.Fatal(err)
	}
	return
}

func holdThread(t *testing.T, home, id string) (path string, letGo func()) {
	t.Helper()
	locks := filepath.Join(home, "thread-writer-locks")
	if err := os.MkdirAll(locks, 0o755); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(locks, id+".lock")
	lf, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := filelock.TryLock(lf); !got || err != nil {
		lf.Close()
		t.Fatalf("lock: %v %v", got, err)
	}
	var once sync.Once
	letGo = func() { once.Do(func() { filelock.Unlock(lf); lf.Close() }) }
	t.Cleanup(letGo)
	return path, letGo
}

func providerTrash(t *testing.T) []string {
	t.Helper()
	kept, _ := filepath.Glob(filepath.Join(settings.Dir(), "trash", "codex-provider", "*"))
	return kept
}
