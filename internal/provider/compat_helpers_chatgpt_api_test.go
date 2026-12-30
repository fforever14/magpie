package provider

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

type fakeOpenAI struct {
	t        *testing.T
	mu       sync.Mutex
	auth     *httptest.Server
	api      *httptest.Server
	forms    []url.Values // what the token endpoint was sent
	revoked  []url.Values
	nonce    string // the ID token's
	scope    string
	noID     bool
	refuse   string // a refresh refused with this OAuth code
	modelsOf string // the token /models was asked with
	sub      string // who the ID token names, "user-1" when ""
	list     string // /v1/models' answer, the usual one when ""
	n        int
}

func newFakeOpenAI(t *testing.T) *fakeOpenAI {
	f := &fakeOpenAI{t: t, scope: "openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"}
	f.auth = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(map[string]any{"issuer": f.auth.URL, "revocation_endpoint": f.auth.URL + "/oauth/revoke"})
		case "/oauth/revoke":
			r.ParseForm()
			f.mu.Lock()
			f.revoked = append(f.revoked, r.PostForm)
			f.mu.Unlock()
		case "/api/accounts/oauth/token":
			r.ParseForm()
			f.mu.Lock()
			defer f.mu.Unlock()
			f.forms = append(f.forms, r.PostForm)
			f.n++
			if r.PostForm.Get("grant_type") == "refresh_token" && f.refuse != "" {
				w.WriteHeader(400)
				json.NewEncoder(w).Encode(map[string]any{"error": f.refuse, "error_description": "no"})
				return
			}
			out := map[string]any{
				"access_token":  "at-" + string(rune('0'+f.n)),
				"refresh_token": "rt-" + string(rune('0'+f.n)),
				"token_type":    "Bearer", "expires_in": 3600, "scope": f.scope,
			}
			if !f.noID {
				out["id_token"] = fakeJWT(map[string]any{"iss": f.auth.URL, "aud": r.PostForm.Get("client_id"),
					"sub": firstNonEmpty(f.sub, "user-1"), "email": "me@example.com", "nonce": f.nonce, "exp": float64(time.Now().Add(time.Hour).Unix()),
					"https://api.openai.com/auth": map[string]any{"chatgpt_plan_type": "plus"}})
			}
			json.NewEncoder(w).Encode(out)
		default:
			http.NotFound(w, r)
		}
	}))
	f.api = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			f.mu.Lock()
			f.modelsOf = r.Header.Get("Authorization")
			list := f.list
			f.mu.Unlock()
			if list != "" {
				io.WriteString(w, list)
				return
			}
			io.WriteString(w, `{"models":[
				{"slug":"gpt-5.5","display_name":"GPT-5.5","visibility":"list","context_window":272000,"input_modalities":["text","image"],"supported_reasoning_levels":[{"effort":"low"},{"effort":"high"}]},
				{"slug":"gpt-hidden","display_name":"Hidden","visibility":"hide"},
				{"slug":"gpt-5.4-mini","display_name":"GPT-5.4 mini","visibility":"list"}]}`)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(f.auth.Close)
	t.Cleanup(f.api.Close)
	t.Cleanup(SIWCForTest(f.auth.URL, f.api.URL+"/v1"))
	old := siwcCallbackAddr
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	siwcCallbackAddr = ln.Addr().String()
	ln.Close()
	t.Cleanup(func() { siwcCallbackAddr = old })
	return f
}

func (f *fakeOpenAI) lastForm() url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.forms[len(f.forms)-1]
}

func signInVia(t *testing.T, f *fakeOpenAI, clientID string, nonce func(string) string) SignInState {
	t.Helper()
	return signInAs(t, f, "", clientID, nonce)
}

func signInAs(t *testing.T, f *fakeOpenAI, user, clientID string, nonce func(string) string) SignInState {
	t.Helper()
	st, err := StartSignInWith(ChatGPTAPIID, SignInOptions{User: user})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { CancelSignIn(st.ID) })
	u, err := url.Parse(st.URL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	f.mu.Lock()
	f.nonce = nonce(q.Get("nonce"))
	f.mu.Unlock()
	back := url.Values{"code": {"the-code"}, "state": {q.Get("state")}, "scope": {q.Get("scope")}}
	if clientID != "" {
		back.Set("client_id", clientID)
	}
	res, err := http.Get(q.Get("redirect_uri") + "?" + back.Encode())
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := WaitSignIn(ctx, st.ID)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func same(s string) string { return s }
