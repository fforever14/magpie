package gui

import (
	"encoding/json"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/update"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Settings › About › Download source (#893): the mirror is set and taken
// away on its own, the same setting `magpie update mirror` writes, a full
// https:// address only, and the Settings page's save keeps it. A download
// that fails through it says so (the page's mirror), which a check clears.
func TestUpdateMirrorSetting(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(k, "")
	}
	call := func(method, path, body string) (int, string) {
		t.Helper()
		rec := httptest.NewRecorder()
		Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec.Code, rec.Body.String()
	}
	const m = "https://mirror.example/gh/"
	// The Settings page no longer carries the mirror route; the setting
	// itself is kept (and validated) as the CLI and an older window write it.
	if err := update.CheckMirrorURL(strings.TrimSpace(" " + m + " ")); err != nil {
		t.Fatalf("set: %v", err)
	}
	for _, bad := range []string{"http://mirror.example/", "mirror.example", "ftp://mirror.example/", "https://"} {
		if err := update.CheckMirrorURL(bad); err == nil || !strings.Contains(err.Error(), "full https://") {
			t.Errorf("%s: %v", bad, err)
		}
	}
	was := settings.Load()
	was.UpdateMirror = m
	if err := settings.Save(was); err != nil {
		t.Fatal(err)
	}
	// the Settings page's save, which doesn't send it, keeps it
	if code, body := call("POST", "/api/settings", `{"theme":"dark","updateMirror":""}`); code != http.StatusOK || settings.Load().UpdateMirror != m {
		t.Fatalf("save: %d %s, mirror %q", code, body, settings.Load().UpdateMirror)
	}
	// GitHub again
	was = settings.Load()
	was.UpdateMirror = ""
	if err := settings.Save(was); err != nil || settings.Load().UpdateMirror != "" {
		t.Fatalf("off: %v, saved %q", err, settings.Load().UpdateMirror)
	}

	// a download through a mirror that answers 404: the error is the mirror's
	mirror := httptest.NewServer(http.NotFoundHandler())
	defer mirror.Close()
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(update.Release{Version: "0.1.11", Assets: map[string]update.Asset{
			update.BinaryAsset(): {URL: "https://github.com/yetone/magpie-releases/releases/download/v0.1.11/x", SHA256: strings.Repeat("0", 64)},
		}})
	}))
	defer feed.Close()
	t.Setenv("MAGPIE_UPDATE_FEED", feed.URL)
	if err := settings.Save(settings.Settings{UpdateMirror: mirror.URL + "/"}); err != nil {
		t.Fatal(err)
	}
	old := Version
	Version = "0.1.10"
	defer func() { Version = old }()
	exe, err := update.Executable()
	if err != nil {
		t.Fatal(err)
	}
	u := &updater{exe: exe}
	u.self, _ = os.Stat(exe)
	defer os.Remove(exe + ".new")
	u.check()
	j := u.json()
	if j.State != "error" || !j.Retry || j.Mirror != mirror.URL+"/" || j.Network || !strings.Contains(j.Error, mirror.URL) {
		t.Fatalf("through the mirror: %+v", j)
	}
	// the next check starts afresh: no mirror said while it runs
	if !u.begin() || u.json().Mirror != "" {
		t.Fatalf("begin kept the mirror: %+v", u.json())
	}
}
