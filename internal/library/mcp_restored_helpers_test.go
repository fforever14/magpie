package library

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tidwall/jsonc"
)

const fakeMode = "MAGPIE_FAKE_MCP"

func TestFakeMCPServer(t *testing.T) {
	mode := os.Getenv(fakeMode)
	if mode == "" {
		t.Skip("run by the checker's tests")
	}
	if f := os.Getenv("MAGPIE_FAKE_MCP_LOG"); f != "" {
		l, _ := os.OpenFile(f, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		fmt.Fprintf(l, "%d\n", os.Getpid())
		l.Close()
	}
	if f := os.Getenv("MAGPIE_FAKE_MCP_CWD"); f != "" {
		wd, _ := os.Getwd()
		os.WriteFile(f, []byte(wd+"\n"+os.Getenv("PWD")), 0o644)
	}
	if mode == "needcwd" {
		// A server that writes into its working directory on start (the
		// doris-mcp-server shape in #1727). Fail loudly if "." is not writable.
		if err := os.MkdirAll(filepath.Join(".", "logs"), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(1)
		}
		mode = "ok"
	}
	if mode == "nohome" {
		// a server that indexes the folder it starts in and refuses home,
		// with fff-mcp 0.11.0's own words (math_milian on Discord)
		wd, _ := os.Getwd()
		h, _ := os.UserHomeDir()
		a, errA := os.Stat(wd)
		b, errB := os.Stat(h)
		if errA == nil && errB == nil && os.SameFile(a, b) {
			fmt.Fprintln(os.Stderr, `Error: "Failed to init file picker: Can not run certain FFF features in a file system root or home directories. Consider smaller per-project directories."`)
			os.Exit(1)
		}
		mode = "ok"
	}
	switch mode {
	case "refuse":
		// a server that turns initialize down and exits at once, its
		// reply the last thing it writes
		sc := bufio.NewScanner(os.Stdin)
		sc.Scan()
		var m struct {
			ID json.RawMessage `json:"id"`
		}
		json.Unmarshal(sc.Bytes(), &m)
		fmt.Printf(`{"jsonrpc":"2.0","id":%s,"error":{"code":-32000,"message":"bad token"}}`+"\n", m.ID)
		fmt.Fprintln(os.Stderr, "giving up")
		os.Exit(4)
	case "sleep":
		time.Sleep(time.Minute)
		os.Exit(0)
	case "exit":
		fmt.Fprintln(os.Stderr, "starting…")
		fmt.Fprintln(os.Stderr, "Error: GITHUB_TOKEN is not set")
		os.Exit(3)
	case "hang":
		// a child of its own, which the check has to end too
		self, _ := os.Executable()
		c := exec.Command(self, "-test.run=^TestFakeMCPServer$")
		c.Env = append(os.Environ(), fakeMode+"=sleep")
		c.Start()
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	// a server that needs its token, as GitHub's does: it exits when the
	// token isn't the one MAGPIE_FAKE_MCP_WANT names
	if want, ok := os.LookupEnv("MAGPIE_FAKE_MCP_WANT"); ok && os.Getenv("MAGPIE_FAKE_MCP_TOKEN") != want {
		fmt.Fprintf(os.Stderr, "Error: bad token %q\n", os.Getenv("MAGPIE_FAKE_MCP_TOKEN"))
		os.Exit(4)
	}
	// ok: a log line on stdout first, as some servers write
	fmt.Println("server starting on stdio")
	sc := bufio.NewScanner(os.Stdin)
	// the calls to "together" waiting for a second one (mcp_hub_notes_test.go)
	type held struct {
		id       int
		tok, who json.RawMessage
	}
	var together []held
	for sc.Scan() {
		var m struct {
			ID     *int   `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
				Meta      json.RawMessage `json:"_meta"`
				// initialize's
				ProtocolVersion string          `json:"protocolVersion"`
				Capabilities    json.RawMessage `json:"capabilities"`
			} `json:"params"`
		}
		json.Unmarshal(sc.Bytes(), &m)
		// the answer to a question "confirm" asked (mcp_hub_ask_test.go):
		// the call it was asked in is answered with it
		var answer struct {
			ID     string          `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if json.Unmarshal(sc.Bytes(), &answer) == nil && answer.Method == "" && strings.HasPrefix(answer.ID, "ask-") {
			text, _ := json.Marshal("answered " + string(answer.Result) + string(answer.Error))
			fmt.Printf(`{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":%s}]}}`+"\n", strings.TrimPrefix(answer.ID, "ask-"), text)
			continue
		}
		switch m.Method {
		case "tools/call":
			// the hub's: "die" ends the server mid-call, "slow" never
			// answers, any other tool says its name, its arguments and the
			// process it ran in, and the _meta it came with if any
			switch m.Params.Name {
			case "die":
				fmt.Fprintln(os.Stderr, "Error: lost the database")
				os.Exit(5)
			case "slow":
				continue
			case "confirm":
				fmt.Printf(`{"jsonrpc":"2.0","id":"ask-%d","method":"elicitation/create","params":{"message":"Go online?","requestedSchema":{"type":"object","properties":{"ok":{"type":"boolean"}}}}}`+"\n", *m.ID)
				continue
			case "logs", "together":
				// a log line and its progress under the call's token, the
				// one call waiting; "together" waits for a second call and
				// tells each its own progress, a log line while both wait
				var meta struct {
					Token json.RawMessage `json:"progressToken"`
				}
				json.Unmarshal(m.Params.Meta, &meta)
				var a struct {
					Who json.RawMessage `json:"who"`
				}
				json.Unmarshal(m.Params.Arguments, &a)
				if len(a.Who) == 0 {
					a.Who = json.RawMessage(`""`)
				}
				calls := []held{{*m.ID, meta.Token, a.Who}}
				if m.Params.Name == "together" {
					if together = append(together, calls[0]); len(together) < 2 {
						continue
					}
					calls, together = together, nil
				}
				fmt.Println(`{"jsonrpc":"2.0","method":"notifications/message","params":{"level":"info","data":"working"}}`)
				for _, c := range calls {
					if len(c.tok) > 0 {
						fmt.Printf(`{"jsonrpc":"2.0","method":"notifications/progress","params":{"progressToken":%s,"progress":1,"total":2,"message":%s}}`+"\n", c.tok, c.who)
					}
				}
				for _, c := range calls {
					text, _ := json.Marshal("done " + string(c.who))
					fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"content":[{"type":"text","text":%s}]}}`+"\n", c.id, text)
				}
				continue
			}
			said := fmt.Sprintf("%s %s pid=%d", m.Params.Name, m.Params.Arguments, os.Getpid())
			if len(m.Params.Meta) > 0 {
				said += " meta=" + string(m.Params.Meta)
			}
			text, _ := json.Marshal(said)
			fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"content":[{"type":"text","text":%s}]}}`+"\n", *m.ID, text)
		case "initialize":
			if f := os.Getenv("MAGPIE_FAKE_MCP_CAPS"); f != "" {
				os.WriteFile(f, m.Params.Capabilities, 0o644)
			}
			// MAGPIE_FAKE_MCP_ONLY: the one version it takes, refusing the
			// others as cpp-mcp does (mcp_version_test.go)
			if only := os.Getenv("MAGPIE_FAKE_MCP_ONLY"); only != "" {
				if m.Params.ProtocolVersion != only {
					fmt.Printf(`{"jsonrpc":"2.0","id":%d,"error":{"code":-32602,"message":"Unsupported protocol version","data":{"supported":[%q],"requested":%q}}}`+"\n", *m.ID, only, m.Params.ProtocolVersion)
					continue
				}
				fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"protocolVersion":%q,"capabilities":{"tools":{}},"serverInfo":{"name":"fake","version":"1"}}}`+"\n", *m.ID, only)
				continue
			}
			fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"protocolVersion":"2025-06-18","capabilities":{"tools":{}},"serverInfo":{"name":"fake","version":"1"}}}`+"\n", *m.ID)
		case "notifications/initialized":
			os.WriteFile(os.Getenv("MAGPIE_FAKE_MCP_INIT"), []byte("yes"), 0o644)
		case "tools/list":
			// file: the reply a real server gave, under this request's id
			if f := os.Getenv("MAGPIE_FAKE_MCP_TOOLS"); f != "" {
				var r map[string]any
				b, _ := os.ReadFile(f)
				json.Unmarshal(b, &r)
				r["id"] = *m.ID
				b, _ = json.Marshal(r)
				fmt.Println(string(b))
				continue
			}
			fmt.Printf(`{"jsonrpc":"2.0","method":"notifications/message","params":{}}`+"\n"+`{"jsonrpc":"2.0","id":%d,"result":{"tools":[{"name":"a"},{"name":"b"},{"name":"c"}]}}`+"\n", *m.ID)
		}
	}
	os.Exit(0)
}

func fakeStdio(t *testing.T, mode string, env map[string]string) *Server {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	e := map[string]string{fakeMode: mode}
	for k, v := range env {
		e[k] = v
	}
	return &Server{Name: "fake", Transport: "stdio", Command: self, Args: []string{"-test.run=^TestFakeMCPServer$"}, Env: e}
}

// mcpHandler is a streamable HTTP server: a session from initialize,
// which tools/list has to carry.
func mcpHandler(t *testing.T, sse bool, seen *http.Header) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(204)
			return
		}
		var m struct {
			ID     *int   `json:"id"`
			Method string `json:"method"`
		}
		json.NewDecoder(r.Body).Decode(&m)
		reply := ""
		switch m.Method {
		case "initialize":
			if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") || !strings.Contains(r.Header.Get("Accept"), "application/json") {
				t.Errorf("Accept %q", r.Header.Get("Accept"))
			}
			w.Header().Set("Mcp-Session-Id", "s-1")
			reply = fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"protocolVersion":"2025-03-26","capabilities":{}}}`, *m.ID)
		case "notifications/initialized":
			w.WriteHeader(202)
			return
		case "tools/list":
			if r.Header.Get("Mcp-Session-Id") != "s-1" {
				http.Error(w, "no session", 400)
				return
			}
			*seen = r.Header.Clone()
			reply = fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"tools":[{"name":"a"},{"name":"b"}]}}`, *m.ID)
		case "tools/call":
			// the hub's: the tool's name back, in the session it was sent in
			reply = fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"content":[{"type":"text","text":"remote %s"}]}}`, *m.ID, r.Header.Get("Mcp-Session-Id"))
		}
		if sse {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\nevent: message\ndata: %s\n\n", reply)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, reply)
	}
}

func numberOf(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int64:
		return int(n)
	}
	return 0
}

// resetRuns ends every session's server, before the test and after it.
func resetRuns(t *testing.T) {
	end := func() {
		runs.Lock()
		all := runs.sessions
		runs.sessions, runs.given, runs.said, runs.wired = nil, nil, nil, nil
		runs.Unlock()
		for _, s := range all {
			s.mu.Lock()
			c := s.child
			s.mu.Unlock()
			s.stop()
			if c != nil {
				<-c.done
			}
		}
	}
	end()
	t.Cleanup(end)
}

// mcpProject is a sandbox with two library servers on no agent and a
// project folder with a .gitignore and a .mcp.json of the user's.
func mcpProject(t *testing.T) (h, proj string) {
	h = sandbox(t)
	ok(t)(SaveServer("", Server{Name: "fs", Transport: "stdio", Command: "npx", Args: []string{"-y", "fs"}}))
	ok(t)(SaveServer("", Server{Name: "docs", Transport: "http", URL: "https://docs.example/mcp"}))
	proj = filepath.Join(t.TempDir(), "app")
	write(t, filepath.Join(proj, ".gitignore"), "node_modules/\n")
	gitInit(t, proj)
	write(t, filepath.Join(proj, ".mcp.json"), `{
  // the team's own
  "mcpServers": {"team": {"command": "team-mcp"}},
  "other": 1
}
`)
	ok(t)(AddProject(proj))
	return h, proj
}

func jsonOf(t *testing.T, p string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(jsonc.ToJSON([]byte(read(t, p))), &m); err != nil {
		t.Fatalf("%s: %v\n%s", p, err, read(t, p))
	}
	return m
}

func servers(t *testing.T, p, key string) map[string]any {
	t.Helper()
	m, _ := jsonOf(t, p)[key].(map[string]any)
	return m
}

// gitInit makes dir a repository's top folder, as git init does.
func gitInit(t *testing.T, dir string) {
	t.Helper()
	write(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main\n")
}
