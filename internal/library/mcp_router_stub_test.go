package library

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/gateway"
)

// fakeRouter is another magpie's router as this one reaches it: its tools
// are tools, and when stream is set, a GET opens its event stream, on which
// say tells its listeners their tools changed.
type fakeRouter struct {
	*httptest.Server
	mu        sync.Mutex
	tools     []string
	stream    bool
	lists     int
	listeners []chan struct{}
}

func newFakeRouter(t *testing.T, stream bool, tools ...string) *fakeRouter {
	t.Helper()
	f := &fakeRouter{tools: tools, stream: stream}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(func() { f.CloseClientConnections(); f.Close() })
	return f
}

func (f *fakeRouter) url() string { return f.URL + gateway.HubMCPAll }

func (f *fakeRouter) set(tools ...string) {
	f.mu.Lock()
	f.tools = tools
	f.mu.Unlock()
}

func (f *fakeRouter) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	stream := f.stream
	f.mu.Unlock()
	if r.Method == http.MethodGet {
		if !stream {
			http.Error(w, "no stream", http.StatusMethodNotAllowed)
			return
		}
		c := make(chan struct{}, 8)
		f.mu.Lock()
		f.listeners = append(f.listeners, c)
		f.mu.Unlock()
		defer func() {
			f.mu.Lock()
			f.listeners = slices.DeleteFunc(f.listeners, func(x chan struct{}) bool { return x == c })
			f.mu.Unlock()
		}()
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		fmt.Fprint(w, ": magpie\n\n")
		w.(http.Flusher).Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-c:
				fmt.Fprint(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/tools/list_changed\"}\n\n")
				w.(http.Flusher).Flush()
			}
		}
	}
	var m struct {
		ID     *int   `json:"id"`
		Method string `json:"method"`
	}
	json.NewDecoder(r.Body).Decode(&m)
	w.Header().Set("Content-Type", "application/json")
	switch m.Method {
	case "initialize":
		w.Header().Set("Mcp-Session-Id", "s-1")
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"protocolVersion":"2025-06-18","capabilities":{"tools":{"listChanged":true}},"serverInfo":{"name":"magpie","title":"Magpie MCP hub · gateway","version":"0.1.4800"}}}`, *m.ID)
	case "tools/list":
		f.mu.Lock()
		f.lists++
		var ts []string
		for _, n := range f.tools {
			ts = append(ts, fmt.Sprintf(`{"name":%q,"description":"Does %s.","inputSchema":{"type":"object"}}`, n, n))
		}
		f.mu.Unlock()
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"tools":[%s]}}`, *m.ID, strings.Join(ts, ","))
	default:
		w.WriteHeader(202)
	}
}

// hubToolsOf is the tools of server the hub gives claude now.
func hubToolsOf(server string) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var out []string
	for _, t := range (theHub{}).Tools(ctx, "claude") {
		if t.Server == server {
			out = append(out, t.Tool)
		}
	}
	slices.Sort(out)
	return out
}

// eventually waits for the hub to give claude want of server.
func eventually(t *testing.T, server string, want []string) {
	t.Helper()
	var got []string
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if got = hubToolsOf(server); slices.Equal(got, want) {
			return
		}
	}
	t.Fatalf("the hub gives %s %v, want %v", server, got, want)
}
