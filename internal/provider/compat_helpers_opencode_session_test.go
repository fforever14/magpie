package provider

import (
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func openCodeAsked(t *testing.T) func() [][2]string {
	t.Helper()
	var mu sync.Mutex
	var asked [][2]string
	rt := openCodeTransport(func(r *http.Request) (*http.Response, error) {
		if r.Body != nil {
			io.Copy(io.Discard, r.Body)
			r.Body.Close()
		}
		s := r.Header.Get("x-opencode-session")
		mu.Lock()
		asked = append(asked, [2]string{r.URL.Path, s})
		mu.Unlock()
		h := http.Header{"Content-Type": {"application/json"}}
		reply, status := `{"type":"error","error":{"type":"invalid_request_error","message":"Request is missing x-opencode-session and cannot be routed efficiently"}}`, 400
		switch {
		case s == "":
		case strings.HasSuffix(r.URL.Path, "/models"):
			reply, status = `{"object":"list","data":[{"id":"glm-5.3","object":"model"}]}`, 200
		default:
			reply, status = `{"id":"c","object":"chat.completion","model":"glm-5.3","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`, 200
		}
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(reply)), Request: r}, nil
	})
	oldT, oldC := http.DefaultTransport, http.DefaultClient.Transport
	http.DefaultTransport, http.DefaultClient.Transport = rt, rt
	t.Cleanup(func() { http.DefaultTransport, http.DefaultClient.Transport = oldT, oldC })
	return func() [][2]string {
		mu.Lock()
		defer mu.Unlock()
		return append([][2]string(nil), asked...)
	}
}

type openCodeTransport func(*http.Request) (*http.Response, error)

func (f openCodeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
