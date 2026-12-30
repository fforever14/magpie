package plugin

import (
	"context"
	"fmt"
	"github.com/yetone/magpie/internal/testenv"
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

func newMovedVendor(t *testing.T) *movedVendor {
	t.Helper()
	v := &movedVendor{held: make(chan struct{}, 8)}
	tokens := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rt := r.Header.Get("X-Refresh-Token")
		v.mu.Lock()
		v.exchanges = append(v.exchanges, rt)
		v.mu.Unlock()
		if rt != movedRefresh {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		io.WriteString(w, `{"access":"at-new-0123456789abcdefghijklmnop","refresh":"rt-new-0123456789abcdefghijklmnop"}`)
	}))
	t.Cleanup(tokens.Close)
	api := testenv.FakeVendor(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/hold") {
			v.mu.Lock()
			hold := v.hold
			v.mu.Unlock()
			v.held <- struct{}{}
			if hold != nil {
				<-hold
			}
			return
		}
		v.mu.Lock()
		v.auths = append(v.auths, r.Header.Get("Authorization"))
		v.mu.Unlock()
		io.WriteString(w, "ok")
	}))
	t.Cleanup(api.Close)
	// a test that fails while a request is held lets it go first, or the
	// vendor's Close waits for it (cleanups run last added first)
	t.Cleanup(v.release)
	t.Setenv("MOVED_TOKEN_URL", tokens.URL)
	return v
}

func movedAccount(t *testing.T, ctx context.Context) string {
	t.Helper()
	abs, _ := filepath.Abs("testdata/movedmem/index.js")
	if _, err := Add(ctx, abs); err != nil {
		t.Fatal(err)
	}
	soon := time.Now().Add(time.Minute).UnixMilli()
	k, err := Import(ctx, "movedco", map[string]any{"type": "oauth", "refresh": movedRefresh, "access": movedAccess, "expires": soon})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func movedSend(ctx context.Context, account string) error {
	res, err := Fetch(ctx, FetchRequest{Provider: "movedco", Account: account, Model: "moved-1", NPM: "@ai-sdk/openai-compatible",
		URL: os.Getenv("FAKE_BASE") + "/chat/completions", Method: "POST", Body: []byte(`{}`)})
	if err != nil {
		return err
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("%d %s", res.StatusCode, b)
	}
	return nil
}

type movedVendor struct {
	mu        sync.Mutex
	exchanges []string // the refresh tokens sent
	auths     []string // each request's Authorization
	hold      chan struct{}
	held      chan struct{}
}

const (
	movedRefresh = "rt-moved-0123456789abcdefghijklmnop"
	movedAccess  = "at-moved-0123456789abcdefghijklmnop"
)

func (v *movedVendor) release() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.hold != nil {
		close(v.hold)
		v.hold = nil
	}
}

func (v *movedVendor) seen() (exchanges, auths []string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]string(nil), v.exchanges...), append([]string(nil), v.auths...)
}
