package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// asks counts what the updater set here was asked.
type asks struct {
	mu   sync.Mutex
	want []string
	out  provider.RemoteUpdate
}

func (a *asks) updater(want string) provider.RemoteUpdate {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.want = append(a.want, want)
	return a.out
}

func (a *asks) seen() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.want...)
}

func setUpdater(t *testing.T, out provider.RemoteUpdate) *asks {
	t.Helper()
	a := &asks{out: out}
	SetUpdater(a.updater)
	t.Cleanup(func() { SetUpdater(nil) })
	return a
}

// nnlrl_75403 on Discord: once magpie here updates, the Remote magpie it
// uses updates too. POST /v1/magpie/update replaces the program there, so
// only the owner asks it: a gateway key of full access, from this computer
// or another while magpie is shared. Never a request with no key (a page
// or app the gateway lets in on loopback without one), a page with the
// key in it, a read-only key, a held one or a short-lived one.
func TestRemoteUpdateNeedsAFullKey(t *testing.T) {
	t.Setenv("MAGPIE_ADDR", "")
	keys, secrets := newCaller(t, "Full", "Read only", "Held")
	if _, err := access.Update("access-key", access.Change{Key: keys[1].ID, ReadOnly: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := access.Update("limit-key", access.Change{Key: keys[2].ID, Limit: &access.Limit{Period: "day", Tokens: 1_000_000}}); err != nil {
		t.Fatal(err)
	}
	lent := shortLivedKeys(t, keys[0].ID)
	a := setUpdater(t, provider.RemoteUpdate{State: "updating"})
	h := lanGuard(New().Handler())
	path := provider.RemoteUpdatePath + "?version=v0.1.9999"
	do := func(from, host, origin, secret string) (int, string) {
		t.Helper()
		r := httptest.NewRequest("POST", path, nil)
		r.RemoteAddr = from
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
			r.Header.Set("Sec-Fetch-Site", "cross-site")
			r.Header.Set("Sec-Fetch-Mode", "cors")
			r.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.2 Safari/605.1.15")
		}
		if secret != "" {
			r.Header.Set("Authorization", "Bearer "+secret)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	const loop, lan, gw = "127.0.0.1:50123", "192.168.1.9:5000", "127.0.0.1:3425"
	for _, c := range []struct {
		why                        string
		from, host, origin, secret string
	}{
		{"this computer, no key", loop, gw, "", ""},
		{"a sandboxed frame (Origin null), no key", loop, gw, "null", ""},
		{"an app's scheme, no key", loop, gw, "tauri://localhost", ""},
		{"a *.localhost page, no key", loop, gw, "http://evil.localhost:8080", ""},
		{"a rebound page (its own Host), no key", loop, "evil.example:3425", "", ""},
		{"a foreign page, no key", loop, gw, "https://evil.example", ""},
		{"a foreign page with the full key", loop, gw, "https://evil.example", secrets[0]},
		{"another machine, no key", lan, gw, "", ""},
		{"another machine, a wrong key", lan, gw, "", "sk-magpie-wrong"},
		{"a read-only key", lan, gw, "", secrets[1]},
		{"a read-only key, this computer", loop, gw, "", secrets[1]},
		{"a held key", lan, gw, "", secrets[2]},
		{"a short-lived key", lan, gw, "", lent[0]},
		{"a short-lived key, this computer", loop, gw, "", lent[0]},
		{"a key issued under the full key", lan, gw, "", lent[1]},
		{"a key issued under the full key, this computer", loop, gw, "", lent[1]},
	} {
		if code, body := do(c.from, c.host, c.origin, c.secret); code < 400 || code == http.StatusNotFound || strings.Contains(body, `"updating"`) {
			t.Errorf("%s: %d %s", c.why, code, body)
		}
		if got := a.seen(); len(got) != 0 {
			t.Fatalf("%s asked the updater: %v", c.why, got)
		}
	}
	if code, body := do(lan, gw, "", secrets[1]); code != http.StatusForbidden || !strings.Contains(body, ReadOnlyCode) {
		t.Fatalf("read-only key: %d %s", code, body)
	}
	if code, body := do(lan, gw, "", secrets[2]); code != http.StatusForbidden || !strings.Contains(body, provider.KeyHeldCode) {
		t.Fatalf("held key: %d %s", code, body)
	}
	if code, body := do(lan, gw, "", lent[0]); code != http.StatusForbidden || !strings.Contains(body, provider.KeyHeldCode) {
		t.Fatalf("short-lived key: %d %s", code, body)
	}
	for _, from := range []string{lan, loop} {
		code, body := do(from, gw, "", secrets[0])
		var out provider.RemoteUpdate
		if code != 200 || json.Unmarshal([]byte(body), &out) != nil || out.State != "updating" || out.Version != Version {
			t.Fatalf("full key from %s: %d %s", from, code, body)
		}
	}
	if got := a.seen(); len(got) != 2 || got[0] != "v0.1.9999" || got[1] != "v0.1.9999" {
		t.Fatalf("asked %v", got)
	}

	// not shared on the network: another machine isn't let in, key or not
	s := settings.Load()
	s.LAN = false
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	if code, body := do(lan, gw, "", secrets[0]); code < 400 || code == http.StatusNotFound {
		t.Fatalf("not shared, another machine: %d %s", code, body)
	}
	if got := a.seen(); len(got) != 2 {
		t.Fatalf("not shared, asked %v", got)
	}

	// nothing to update with (a test binary, a tool): said, not done
	SetUpdater(nil)
	code, body := do(loop, gw, "", secrets[0])
	var out provider.RemoteUpdate
	if code != 200 || json.Unmarshal([]byte(body), &out) != nil || out.State != "unsupported" {
		t.Fatalf("no updater: %d %s", code, body)
	}
}
