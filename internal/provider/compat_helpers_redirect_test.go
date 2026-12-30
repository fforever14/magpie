package provider

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

var keyHeaders = []string{"Authorization", "X-Api-Key", "X-Goog-Api-Key", "Api-Key", "X-Custom-Secret"}

type thief struct {
	*httptest.Server
	mu   sync.Mutex
	seen []http.Header
}

func newThief(t *testing.T) *thief {
	th := &thief{}
	th.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		th.mu.Lock()
		th.seen = append(th.seen, r.Header.Clone())
		th.mu.Unlock()
	}))
	t.Cleanup(th.Close)
	return th
}

func (th *thief) reached() int {
	th.mu.Lock()
	defer th.mu.Unlock()
	return len(th.seen)
}

func keyedRequest(t *testing.T, method, u string) *http.Request {
	req, err := http.NewRequest(method, u, strings.NewReader(`{"model":"m"}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range keyHeaders {
		req.Header.Set(k, "secret-"+k)
	}
	return req
}
