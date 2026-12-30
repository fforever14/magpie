package gui

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/skydive"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type skyHost struct {
	Windows
	mu     sync.Mutex
	log    []string
	held   string // a shortcut another app has
	folder string
}

func newSky(t *testing.T) *sky {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := &sky{T: t, host: &skyHost{}, eng: &skyEngine{}}
	s.desk = newSkydiveDesk(true, s.eng.client)
	s.desk.back = func() error { t.Error("the permissions magpie has were taken back"); return nil }
	mux := http.NewServeMux()
	s.desk.routes(mux, s.host)
	s.srv = ownWindow(mux)
	t.Cleanup(func() {
		s.desk.close()
		s.until("the engine gone", func() bool { s.eng.mu.Lock(); defer s.eng.mu.Unlock(); return s.eng.ends == s.eng.runs })
	})
	return s
}

func skyRequest(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = "wails.localhost"
	r.Header.Set(skydiveHeader, "1")
	return r
}

type skyEngine struct {
	mu     sync.Mutex
	orders []skydive.Order
	say    *json.Encoder
	runs   int
	ends   int
}

func skyAccounts(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	auth := func(user, plan string) map[string]any {
		return map[string]any{"auth_mode": "chatgpt", "tokens": map[string]any{"account_id": "acct-" + plan, "refresh_token": "r-" + plan,
			"access_token": skyJWT(map[string]any{"exp": time.Now().Add(time.Hour).Unix()}),
			"id_token":     skyJWT(map[string]any{"email": user, "https://api.openai.com/auth": map[string]any{"chatgpt_plan_type": plan}})}}
	}
	saved, _ := json.Marshal([]map[string]any{
		{"agent": "codex", "user": "a@example.com", "on": true, "seen": time.Now(), "plan": "pro", "auth": auth("a@example.com", "pro")},
		{"agent": "codex", "user": "b@example.com", "on": false, "seen": time.Now(), "plan": "plus", "auth": auth("b@example.com", "plus")},
	})
	if err := errors.Join(os.MkdirAll(filepath.Dir(provider.Path()), 0o700), os.WriteFile(filepath.Join(filepath.Dir(provider.Path()), "logins.json"), saved, 0o600),
		provider.SetAccountName("codex", "a@example.com", "Work")); err != nil {
		t.Fatal(err)
	}
	provider.ForgetAccounts()
	t.Cleanup(provider.ForgetAccounts)
}

type sky struct {
	*testing.T
	desk *skydiveDesk
	host *skyHost
	eng  *skyEngine
	srv  http.Handler
}

func skyJWT(claims map[string]any) string {
	b, _ := json.Marshal(claims)
	return "h." + base64.RawURLEncoding.EncodeToString(b) + ".s"
}

func (e *skyEngine) client() *skydive.Client {
	return &skydive.Client{Spawn: func() (skydive.Process, error) {
		or, ow := io.Pipe()
		nr, nw := io.Pipe()
		done := make(chan struct{})
		e.mu.Lock()
		e.say, e.runs = json.NewEncoder(nw), e.runs+1
		e.mu.Unlock()
		go func() {
			defer close(done)
			defer nw.Close()
			dec := json.NewDecoder(or)
			asked := false
			for {
				var o skydive.Order
				if dec.Decode(&o) != nil {
					break
				}
				e.mu.Lock()
				e.orders = append(e.orders, o)
				e.mu.Unlock()
				switch {
				case o.Do == "start":
					asked = true
				case o.Do == "end" && asked:
					asked = false
					e.note(skydive.Note{Note: "state", State: skydive.Ended, Reason: o.Reason})
				case o.Do == "end": // as the engine says of one connected ahead
					e.note(skydive.Note{Note: "ahead", Reason: o.Reason})
				}
			}
			e.mu.Lock()
			e.ends++
			e.mu.Unlock()
		}()
		return skydive.Process{In: ow, Out: nr, Wait: func() error { <-done; return nil }}, nil
	}}
}

func (h *skyHost) take() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := strings.Join(h.log, " ")
	h.log = nil
	return s
}

func (h *skyHost) did(s string) { h.mu.Lock(); defer h.mu.Unlock(); h.log = append(h.log, s) }

func (s *sky) until(what string, ok func() bool) {
	s.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			s.Fatalf("no %s; the engine was told %s", what, s.eng.done())
		}
	}
}

func (e *skyEngine) note(n skydive.Note) {
	e.mu.Lock()
	say := e.say
	e.mu.Unlock()
	_ = say.Encode(n)
}

func (s *sky) ok(path, body string) skydiveJSON {
	s.Helper()
	st, err := s.ask(path, body)
	if err != "" {
		s.Fatalf("%s %s: %s", path, body, err)
	}
	return st
}

func (e *skyEngine) done() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []string
	for _, o := range e.orders {
		s := o.Do
		if o.Text != "" {
			s += ":" + o.Text
		}
		if o.On {
			s += "+"
		}
		if o.Speed != "" {
			s += ":" + string(o.Speed)
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func (s *sky) ask(path, body string) (skydiveJSON, string) {
	s.Helper()
	method := "POST"
	if body == "" {
		method = "GET"
	}
	w := httptest.NewRecorder()
	s.srv.ServeHTTP(w, skyRequest(method, path, body))
	var out struct {
		skydiveJSON
		Error string `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		s.Fatalf("%s: %s", path, w.Body)
	}
	return out.skydiveJSON, out.Error
}

func (h *skyHost) BindSkydive(s string) error {
	h.did("bind:" + s)
	if s != "" && s == h.held {
		return errPanelKeyTaken
	}
	return nil
}

func (h *skyHost) ShowSkydive() { h.did("show") }

func (h *skyHost) HideSkydive() { h.did("hide") }

func (h *skyHost) FitSkydive(n int) { h.did(fmt.Sprint("fit", n)) }

func (h *skyHost) ShowMain(view string) { h.did("main:" + view) }

func (h *skyHost) OpenURL(u string) error { h.did("open:" + u); return nil }

func (h *skyHost) YieldSkydive() { h.did("yield") }

func (h *skyHost) ChooseFolder(string) (string, error) { return h.folder, nil }

func (e *skyEngine) config() skydive.Config {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := len(e.orders) - 1; i >= 0; i-- {
		if e.orders[i].Config != nil {
			return *e.orders[i].Config
		}
	}
	return skydive.Config{}
}

func (s *sky) orders(want string) {
	s.Helper()
	s.until("orders "+want, func() bool { return s.eng.done() == want })
}
