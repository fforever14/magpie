package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/sessions"
	"github.com/yetone/magpie/internal/settings"
)

// The Sessions page's consent and Settings' rows (RustCats on X): a fresh
// install's /api/sessions/reads lists the agents found, none on; allow
// selected reads that agent only, and Settings turns it off again.
func TestSessionReadsRoutes(t *testing.T) {
	h := sandboxHome(t)
	claude := filepath.Join(h, ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	f := filepath.Join(claude, "projects", "-work-app", "sess1.jsonl")
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"user","timestamp":"2026-09-20T10:00:00Z","message":{"role":"user","content":"my secret plan"},"cwd":"/work/app","sessionId":"sess1"}`
	if err := os.WriteFile(f, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// a fresh install as SettleReads leaves it: decided, not asked
	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{}
	}); err != nil {
		t.Fatal(err)
	}
	sessions.Reset()
	t.Cleanup(sessions.Reset)

	mux := http.NewServeMux()
	sessionReadsRoutes(mux)
	call := func(method, path, body string) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	var r readsJSON
	json.Unmarshal(call("GET", "/api/sessions/reads", ""), &r)
	if r.Asked || r.All || len(r.Found) != 1 || r.Found[0].Agent != "claude" || r.Found[0].On {
		t.Fatalf("fresh reads = %+v, want claude found and off", r)
	}
	// allow selected, Claude Code on
	json.Unmarshal(call("POST", "/api/sessions/reads", `{"all":false,"agents":{"claude":true}}`), &r)
	if !r.Asked || r.All || !r.Found[0].On {
		t.Fatalf("after allow selected: %+v", r)
	}
	if !sessions.Reads("claude") {
		t.Fatal("claude not readable after allow selected")
	}

	// Settings turns it off
	json.Unmarshal(call("POST", "/api/sessions/reads", `{"agents":{"claude":false}}`), &r)
	if !r.Asked || r.Found[0].On || sessions.Reads("claude") {
		t.Fatalf("claude turned off: %+v", r)
	}

	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/sessions/reads", strings.NewReader("{")))
	if w.Code == 200 {
		t.Fatal("a body that isn't JSON was taken")
	}
}

// An agent installed after "allow selected" (baysonfox on X: Antigravity
// 2.0's sessions showed only while it was connected to magpie, agy CLI's
// always). The choice read agy only, and nothing asked about the app found
// later. /api/sessions/reads marks it new; allowing it names it on, and keeping
// it off names it off and it isn't new again.
// The app's folder is a real Antigravity 2.30 one (testdata/antigravity-2.30,
// written by its language server on Windows), agy's a real agy CLI's.
func TestSessionReadsNewAgent(t *testing.T) {
	for _, allow := range []bool{true, false} {
		t.Run(map[bool]string{true: "allow", false: "keep off"}[allow], func(t *testing.T) {
			h := sandboxHome(t)
			copyTree(t, "../sessions/testdata/agy-sessions", filepath.Join(h, ".gemini", "antigravity-cli"))
			copyTree(t, "../sessions/testdata/antigravity-2.30", filepath.Join(h, ".gemini", "antigravity"))
			// the choice made before the app was installed: agy only
			if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
				return &settings.SessionReads{Asked: true, Agents: map[string]bool{"agy": true}}
			}); err != nil {
				t.Fatal(err)
			}
			sessions.Reset()
			t.Cleanup(sessions.Reset)
			mux := http.NewServeMux()
			sessionReadsRoutes(mux)
			call := func(method, path, body string) []byte {
				t.Helper()
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
				if w.Code != 200 {
					t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
				}
				return w.Body.Bytes()
			}
			of := func(r readsJSON, agent string) readAgentJSON {
				t.Helper()
				for _, f := range r.Found {
					if f.Agent == agent {
						return f
					}
				}
				t.Fatalf("%s not found: %+v", agent, r.Found)
				return readAgentJSON{}
			}
			var r readsJSON
			json.Unmarshal(call("GET", "/api/sessions/reads", ""), &r)
			if a := of(r, "antigravity"); a.On || !a.New {
				t.Fatalf("antigravity found after allow selected = %+v, want off and new", a)
			}
			if a := of(r, "agy"); !a.On || a.New {
				t.Fatalf("agy, named on = %+v", a)
			}
			body := `{"agents":{"antigravity":false}}`
			if allow {
				body = `{"agents":{"antigravity":true}}`
			}
			// a fresh value: new is left out when false
			r = readsJSON{}
			json.Unmarshal(call("POST", "/api/sessions/reads", body), &r)
			a := of(r, "antigravity")
			if a.New || a.On != allow {
				t.Fatalf("after the answer: %+v", a)
			}
			if s := settings.Shared().SessionReads; s == nil || s.All || !s.Agents["agy"] {
				t.Fatalf("the answer changed the rest of the choice: %+v", s)
			}
			if sessions.Reads("antigravity") != allow {
				t.Fatalf("antigravity read=%v, want %v", sessions.Reads("antigravity"), allow)
			}
		})
	}
}

// Only a choice that reads agents by name finds one new: allow all reads
// those found later, and before the choice the consent asks about all.
func TestSessionReadsNewOnlyWhenNamed(t *testing.T) {
	for name, r := range map[string]*settings.SessionReads{
		"not asked":    {},
		"allow all":    {Asked: true, All: true},
		"all, agy off": {Asked: true, All: true, Agents: map[string]bool{"agy": false}},
	} {
		t.Run(name, func(t *testing.T) {
			h := sandboxHome(t)
			copyTree(t, "../sessions/testdata/antigravity-2.30", filepath.Join(h, ".gemini", "antigravity"))
			if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads { return r }); err != nil {
				t.Fatal(err)
			}
			for _, f := range readsNow().Found {
				if f.New {
					t.Fatalf("%s new under %+v", f.Agent, r)
				}
			}
		})
	}
}
