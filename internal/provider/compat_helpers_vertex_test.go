package provider

import (
	"bytes"
	"cmp"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/yetone/magpie/internal/testenv"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func vertexHome(t *testing.T) string {
	t.Helper()
	isolate(t)
	h := t.TempDir()
	testenv.SetHome(t, h)
	t.Setenv("APPDATA", filepath.Join(h, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(h, "AppData", "Local"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(h, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(h, ".local", "state"))
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "")
	t.Setenv("CLOUDSDK_CONFIG", "")
	forgetVertexTokens()
	t.Cleanup(forgetVertexTokens)
	return h
}

func gcloudCredentials(home string) string {
	dir := filepath.Join(home, ".config", "gcloud")
	if runtime.GOOS == "windows" {
		dir = filepath.Join(os.Getenv("APPDATA"), "gcloud")
	}
	return filepath.Join(dir, "application_default_credentials.json")
}

type vertexGoogle struct {
	url  string
	quit chan struct{} // closed as the test ends, for a request still held
	got  chan struct{} // told of a token request held
	mu   sync.Mutex
	// set before the request it is for
	answers vertexAnswers
	// what each was sent
	tokens, iam, vertex []vertexCall
}

type vertexAnswers struct {
	expiresIn int
	slow      time.Duration
	status    int
	reply     string
	held      bool
	gate      chan struct{}
	iamLife   time.Duration
	iamStatus int
	iamReply  string
}

type vertexCall struct {
	path   string // as it was sent, escaped
	header http.Header
	body   string
}

func newVertexGoogle(t *testing.T) *vertexGoogle {
	t.Helper()
	f := &vertexGoogle{quit: make(chan struct{}), got: make(chan struct{}, 1)}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(f.quit) }) // before Close, which waits for a held request
	f.url = srv.URL
	t.Cleanup(VertexForTest(srv.URL+"/vertex", srv.URL+"/token", srv.URL+"/iam/v1"))
	return f
}

func (f *vertexGoogle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	c := vertexCall{r.URL.EscapedPath(), r.Header.Clone(), string(b)}
	token, iam, vertex := r.URL.Path == "/token", strings.HasPrefix(r.URL.Path, "/iam/v1/"), strings.HasPrefix(r.URL.Path, "/vertex/")
	f.mu.Lock()
	n := 0
	switch {
	case token:
		f.tokens = append(f.tokens, c)
		n = len(f.tokens)
	case iam:
		f.iam = append(f.iam, c)
		n = len(f.iam)
	case vertex:
		f.vertex = append(f.vertex, c)
	}
	a := f.answers
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if token && a.gate != nil {
		select {
		case f.got <- struct{}{}:
		default:
		}
		select {
		case <-a.gate:
		case <-r.Context().Done():
			return
		case <-f.quit:
			return
		}
	}
	switch {
	case token && a.held:
		select {
		case f.got <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-f.quit:
		}
	case token && a.status != 0:
		time.Sleep(a.slow)
		w.WriteHeader(a.status)
		io.WriteString(w, a.reply)
	case token:
		time.Sleep(a.slow)
		fmt.Fprintf(w, `{"access_token":"ya29.minted-%d","expires_in":%d,"scope":"https://www.googleapis.com/auth/cloud-platform","token_type":"Bearer"}`, n, cmp.Or(a.expiresIn, 3599))
	case iam && a.iamStatus != 0:
		w.WriteHeader(a.iamStatus)
		io.WriteString(w, a.iamReply)
	case iam:
		fmt.Fprintf(w, `{"accessToken":"ya29.impersonated-%d","expireTime":%q}`, n, time.Now().Add(cmp.Or(a.iamLife, time.Hour)).UTC().Format(time.RFC3339))
	case vertex && strings.Contains(r.URL.Path, "/models/gemini-9-pro:"):
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, "{\"error\":{\"code\":404,\"message\":\"Publisher Model `projects/acme-vertex/locations/global/publishers/google/models/gemini-9-pro` was not found or your project does not have access to it. Please ensure you are using a valid model version. For more information, see: https://cloud.google.com/vertex-ai/generative-ai/docs/learn/model-versions\",\"status\":\"NOT_FOUND\"}}")
	case vertex && strings.HasSuffix(r.URL.Path, ":rawPredict") && strings.Contains(r.URL.Path, "/publishers/anthropic/models/"):
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"msg_vrtx_1","type":"message","role":"assistant","model":"claude-sonnet-5-5","content":[{"type":"text","text":"Hi"}],"stop_reason":"max_tokens","usage":{"input_tokens":8,"output_tokens":1}}`)
	case vertex && strings.HasSuffix(r.URL.Path, "/endpoints/openapi/chat/completions"):
		// a partner model, on Google's OpenAI-compatible chat completions,
		// answered as its docs show
		io.WriteString(w, `{"id":"chatcmpl-1","object":"chat.completion","created":1761609600,"model":"deepseek-ai/deepseek-v4.1-flash-maas","choices":[{"index":0,"message":{"role":"assistant","content":"Hi"},"finish_reason":"length"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
	case vertex:
		io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"Hi"}]},"finishReason":"MAX_TOKENS"}],"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":1,"totalTokenCount":2},"modelVersion":"gemini-3.8-flash"}`)
	default:
		http.NotFound(w, r)
	}
}

func (f *vertexGoogle) tokenCalls() []vertexCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.tokens)
}

func (f *vertexGoogle) iamCalls() []vertexCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.iam)
}

func (f *vertexGoogle) vertexCalls() []vertexCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.vertex)
}

func vertexUser(refresh string) map[string]any {
	return map[string]any{
		"account":          "",
		"client_id":        "1234567890-vertextest.apps.googleusercontent.com",
		"client_secret":    "vertex-test-secret",
		"quota_project_id": "acme-vertex",
		"refresh_token":    refresh,
		"type":             "authorized_user",
		"universe_domain":  "googleapis.com",
	}
}

func vertexServiceKey(email, keyID, key string) map[string]any {
	return map[string]any{
		"type":                        "service_account",
		"project_id":                  "acme-vertex",
		"private_key_id":              keyID,
		"private_key":                 key,
		"client_email":                email,
		"client_id":                   "104857600123456789012",
		"auth_uri":                    "https://accounts.google.com/o/oauth2/auth",
		"token_uri":                   "https://oauth2.googleapis.com/token",
		"auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
		"client_x509_cert_url":        "https://www.googleapis.com/robot/v1/metadata/x509/" + url.PathEscape(email),
		"universe_domain":             "googleapis.com",
	}
}

func vertexImpersonation(at string, delegates []string, source any) map[string]any {
	return map[string]any{
		"delegates":                         delegates,
		"service_account_impersonation_url": at,
		"source_credentials":                source,
		"type":                              "impersonated_service_account",
	}
}

var vertexRSA = sync.OnceValues(func() (*rsa.PrivateKey, error) { return rsa.GenerateKey(rand.Reader, 2048) })

func vertexAt(loc, file string) Provider {
	return Provider{ID: "vertex-prod", Name: "Vertex prod", Preset: VertexPreset,
		Vertex: &Vertex{Project: "acme-vertex", Location: loc, Credentials: file}}
}

func signVertex(ctx context.Context, p Provider, model string) (string, error) {
	body := []byte(`{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Base(Gemini)+VertexPath(model), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	err = p.Sign(ctx, req, Gemini, body)
	return req.Header.Get("Authorization"), err
}

func jwtOf(t *testing.T, jwt string, pub *rsa.PublicKey) (head, claims map[string]any) {
	t.Helper()
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatalf("no JWT: %q", jwt)
	}
	var seg [3][]byte
	for i, s := range parts {
		b, err := base64.RawURLEncoding.DecodeString(s)
		if err != nil {
			t.Fatalf("the JWT's part %d isn't unpadded base64url: %v", i, err)
		}
		seg[i] = b
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], seg[2]); err != nil {
		t.Fatalf("the JWT's signature doesn't verify with the key's public half: %v", err)
	}
	if json.Unmarshal(seg[0], &head) != nil || json.Unmarshal(seg[1], &claims) != nil {
		t.Fatalf("the JWT's header or claims aren't JSON: %s %s", seg[0], seg[1])
	}
	return head, claims
}

type waitCtx struct {
	context.Context
	waiting chan<- struct{}
	once    sync.Once
}

func (c *waitCtx) Done() <-chan struct{} {
	c.once.Do(func() { c.waiting <- struct{}{} })
	return c.Context.Done()
}
