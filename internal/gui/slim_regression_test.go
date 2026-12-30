package gui

import (
	"encoding/base64"
	"encoding/json"
	"github.com/yetone/magpie/internal/backup"
	"github.com/yetone/magpie/internal/library"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The old agent restore routes are gone with the fresh-start scope: they
// answer 404, not a success with nothing restored.
func TestRetiredAgentRoutesAreGone(t *testing.T) {
	sandboxHome(t)
	h := Handler(nil, nil)
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/agents/retired", ""},
		{"POST", "/api/agents/retired", `{}`},
		{"POST", "/api/agents/retired/codex", `{}`},
		{"GET", "/api/agents/retired/codex", ""},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, strings.NewReader(c.body)))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s = %d %s, want 404", c.method, c.path, rec.Code, rec.Body)
		}
	}
}

// A backup whose Library is another format (negative, 0 or newer) is
// refused in the preview and refused before applying, never shown as ok.
func TestBackupLookRefusesForeignLibraryVersion(t *testing.T) {
	sandboxHome(t)
	mux := http.NewServeMux()
	backupRoutes(mux, folderOnly{})
	post := func(path string, body any) (int, map[string]any) {
		t.Helper()
		b, _ := json.Marshal(body)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", path, strings.NewReader(string(b))))
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	for _, v := range []int{-2, -1, 0, 3, 99} {
		b := backup.Bundle{Version: backup.BundleVersion, Library: &library.Bundle{V: v}}
		data, err := backup.Seal(b, "pw")
		if err != nil {
			t.Fatal(err)
		}
		enc := base64.StdEncoding.EncodeToString(data)
		code, out := post("/api/backup/look", map[string]any{"data": enc, "pass": "pw"})
		if code != http.StatusOK {
			t.Fatalf("V=%d look: %d %v", v, code, out)
		}
		lib, _ := out["library"].(string)
		if !strings.HasPrefix(lib, "refused: ") {
			t.Fatalf("V=%d library preview = %q, want refused: …", v, lib)
		}
		// applying with the Library ticked fails before anything is written
		code, _ = post("/api/backup/import", map[string]any{"data": enc, "pass": "pw", "library": true})
		if code == http.StatusOK {
			t.Fatalf("V=%d import with library: true succeeded", v)
		}
	}
	// the current format passes the preview
	okData, err := backup.Seal(backup.Bundle{Version: backup.BundleVersion, Library: &library.Bundle{V: 2}}, "pw")
	if err != nil {
		t.Fatal(err)
	}
	code, out := post("/api/backup/look", map[string]any{"data": base64.StdEncoding.EncodeToString(okData), "pass": "pw"})
	if code != http.StatusOK || out["library"] != "ok" {
		t.Fatalf("current library preview: %d %v", code, out)
	}
}

// The MCP write endpoints re-dispatched after the slimming are routed to
// their implementations, not 404, and their changes come back in the view.
func TestMCPWriteRoutesAreDispatched(t *testing.T) {
	sandboxHome(t)
	h := Handler(nil, nil)
	post := func(path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", path, strings.NewReader(body)))
		return rec
	}
	read := func() (srv *library.Server, noTrack bool) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/library", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("library view: %d %s", rec.Code, rec.Body)
		}
		var v struct {
			Servers    []library.Server
			MCPNoTrack bool `json:"mcpNoTrack"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		if len(v.Servers) > 0 {
			srv = &v.Servers[0]
		}
		return srv, v.MCPNoTrack
	}
	if rec := post("/api/library/servers/save", `{"old":"","server":{"name":"notes","transport":"stdio","command":"/usr/local/bin/notes-mcp"}}`); rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	for _, c := range []struct {
		path, body string
		check      func(srv *library.Server, noTrack bool) string
	}{
		{"/api/library/servers/agents", `{"name":"notes","agents":["claude"]}`, func(srv *library.Server, _ bool) string {
			if srv == nil || !strings.Contains(strings.Join(srv.Agents, ","), "claude") {
				return "agents not saved"
			}
			return ""
		}},
		{"/api/library/servers/router", `{"name":"notes","on":true}`, func(srv *library.Server, _ bool) string {
			if srv == nil || srv.Hub != "" {
				return "hub not set to router"
			}
			return ""
		}},
		{"/api/library/servers/no-track", `{"on":true}`, func(_ *library.Server, noTrack bool) string {
			if !noTrack {
				return "no-track not saved"
			}
			return ""
		}},
		{"/api/library/servers/on", `{"name":"notes","on":false}`, func(srv *library.Server, _ bool) string {
			if srv == nil || !srv.Hidden {
				return "server not hidden"
			}
			return ""
		}},
		{"/api/library/servers/on-some", `{"names":["notes"],"on":true}`, func(srv *library.Server, _ bool) string {
			if srv == nil || srv.Hidden {
				return "server not shown again"
			}
			return ""
		}},
		{"/api/library/servers/agents-all", `{"agents":["claude"],"on":true}`, func(srv *library.Server, _ bool) string {
			if srv == nil || !strings.Contains(strings.Join(srv.Agents, ","), "claude") {
				return "agents-all not saved"
			}
			return ""
		}},
		{"/api/library/servers/agents-some", `{"names":["notes"],"agents":["claude"],"on":true}`, func(srv *library.Server, _ bool) string {
			if srv == nil || !strings.Contains(strings.Join(srv.Agents, ","), "claude") {
				return "agents-some not saved"
			}
			return ""
		}},
		{"/api/library/servers/remove", `{"name":"notes"}`, func(srv *library.Server, _ bool) string {
			if srv != nil {
				return "server not removed"
			}
			return ""
		}},
	} {
		rec := post(c.path, c.body)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: %d %s", c.path, rec.Code, rec.Body)
			continue
		}
		srv, noTrack := read()
		if why := c.check(srv, noTrack); why != "" {
			t.Errorf("%s: %s (response %s)", c.path, why, rec.Body)
		}
	}
}
