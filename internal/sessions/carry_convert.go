package sessions

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/yetone/magpie/internal/proc"
	"io"
	"os"
	"sync"
	"time"
)

// Carrying a conversation over to an agent that can't read the session's
// own file (0xPlato on X): Claude Code's is converted into a new Codex
// session, and Codex's into a new Claude Code session, each in that agent's
// own folder and form, so its own resume opens it. The source file is only
// read. OpenCode (carry_opencode.go), Grok Build (carry_grok.go), Pi and
// oh-my-pi (carry_pi.go) are read and written through the same items, so
// each of the six goes on in any other. Raft's and Cindy's agents (Pi's
// files) and Qoder's CLI (Claude Code's) are read the same way, and go on
// in those six.
//
// What goes over: what the user and the agent said, a shell command and what
// it printed as the target's own tool call and result (Claude Code's Bash,
// Codex's exec_command), every other tool's call and result as words the
// agent said (the target has no tool of that name), and the user's pasted
// images. What doesn't: reasoning. Claude Code's thinking is checked by its
// signature and Codex's by its encrypted_content, neither of which the other
// vendor can read, and a summary of it is only what the model thought. The
// target picks its model as it does for any resumed session: Codex from its
// config.toml (the rollout names none and keeps no base_instructions, so
// Codex uses its own), Claude Code from its settings; the assistant lines
// say "<synthetic>", Claude Code's own name for a line no model wrote here,
// so magpie's usage counts none of them as a call.
//
// The conversion runs when the user asks for it (CarryOver), never on a
// listing, and the one made from a file's bytes is handed back again while
// it is there, so a second click doesn't make a second session.

// carryItem is one thing said in a conversation, in neither agent's form.
type carryItem struct {
	Kind   string   // user | assistant | call | result
	Text   string   // what was said; a result's output
	Images []string // a user's images, as data: URLs
	// a call's: its tool and input, the shell line when it ran one, and
	// the folder it ran in
	Name    string
	Input   string
	Shell   string
	Workdir string
	ID      string // a call's, and its result's
	IsError bool
	// a call's result, once paired
	Result string
	Done   bool
	Time   time.Time
}

// carryResultMax is the most of one tool's output carried over: the rest is
// cut, as a model's context would have cut it.
const carryResultMax = 64 << 10

// CarryResult is a session carried over: the new one, and the line that
// opens it in its folder.
type CarryResult struct {
	Agent   string `json:"agent"`
	ID      string `json:"id"`
	Path    string `json:"path"`
	Command string `json:"command"`
}

// convertsTo are the agents a session of an agent can be converted for,
// in the order they are offered.
var convertsTo = map[string][]string{
	"kirocrew": {"codex", "claude", "pi"},
	"claude":   {"codex", "opencode", "grok", "pi", "omp"},
	"codex":    {"claude", "opencode", "grok", "pi", "omp"},
	"opencode": {"claude", "codex", "grok", "pi", "omp"},
	"grok":     {"claude", "codex", "opencode", "pi", "omp"},
	// a Pi session goes on in omp natively too (carries)
	"pi":  {"claude", "codex", "opencode", "grok"},
	"omp": {"claude", "codex", "opencode", "grok", "pi"},
	// read only: Raft's and Cindy's agents are Pi files their app starts,
	// and Qoder's CLI keeps Claude Code's form, but no line of magpie's
	// would open a session written for them
	"raft":     {"claude", "codex", "opencode", "grok", "pi"},
	"cindy":    {"claude", "codex", "opencode", "grok", "pi"},
	"qoder":    {"claude", "codex", "opencode", "grok", "pi", "omp"},
	"qoder-cn": {"claude", "codex", "opencode", "grok", "pi", "omp"},
}

// agentThere says whether an agent is installed: its command, or its folder.
// A var so tests can say. Answers are kept a little while, as the listing
// asks it of every session on every read, and only for the places they
// were looked for in: an answer kept by the agent's name alone was given
// for another folder, HOME or PATH for up to thereFor (#9593), so one
// listing offered a carry the next didn't.
var agentThere = func(agent string) bool {
	dir := ""
	switch agent {
	case "claude":
		dir = ClaudeDir()
	case "codex":
		dir = CodexDir()
	case "opencode":
		// a session is made by OpenCode's own importer: no folder
	case "grok":
		dir = GrokDir()
	case "pi":
		dir = PiDir()
	case "omp":
		dir = OmpDir()
	default:
		return false
	}
	home, _ := os.UserHomeDir()
	where := thereWhere{dir, home, os.Getenv("PATH")}
	thereMu.Lock()
	defer thereMu.Unlock()
	if t, ok := thereAt[agent]; ok && t.where == where && time.Since(t.at) < thereFor {
		return t.ok
	}
	ok := lookOK(agent) || dir != "" && dirOK(dir)
	thereAt[agent] = there{ok, time.Now(), where}
	return ok
}

// thereFor is how long agentThere's answer for one place stands.
const thereFor = 30 * time.Second

// thereWhere is where agentThere looked: the agent's folder, and the home
// and PATH its command is found by (lookOK).
type thereWhere struct{ dir, home, path string }

type there struct {
	ok    bool
	at    time.Time
	where thereWhere
}

var (
	thereMu sync.Mutex
	thereAt = map[string]there{}
)

// forgetThere lets agentThere's answers go: a new start (Reset) looks again.
func forgetThere() {
	thereMu.Lock()
	clear(thereAt)
	thereMu.Unlock()
}

// lookOK says whether a command is installed, found as the Agents page
// finds an agent's (agent's binAt): on magpie's PATH, else in a folder a
// user's tools are installed in (nvm, fnm, mise, bun, pnpm, Volta, npm's
// prefix), else, on Windows, on the PATH the registry has now
// (proc.FindTool). magpie's own PATH alone misses a Pi installed under a
// Node manager its PATH doesn't reach, and its sessions lost Resume while
// the Agents page listed Pi (eachgo on Discord).
func lookOK(name string) bool { return proc.FindTool(name) != "" }
func dirOK(dir string) bool   { st, err := os.Stat(dir); return err == nil && st.IsDir() }

// carried keeps the session made from a file's bytes for a target.
var (
	carriedMu sync.Mutex
	carried   = map[carryKey]CarryResult{}
)

type carryKey struct {
	path, to, cwd string
	crew          [sha256.Size]byte
	size          int64
	mod           time.Time
}

// ErrCarryFolder asks the desktop to pick the project for the new
// session when Crew's project is remote, absent or has moved.
var ErrCarryFolder = errors.New("choose an existing project folder to continue this Kiro Crew session")

// ---- reading Claude Code

type ccCarryLine struct {
	Type        string `json:"type"`
	UUID        string `json:"uuid"`
	ParentUUID  string `json:"parentUuid"`
	IsSidechain bool   `json:"isSidechain"`
	IsMeta      bool   `json:"isMeta"`
	Timestamp   string `json:"timestamp"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type ccCarryBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
	Source    struct {
		Type      string `json:"type"`
		MediaType string `json:"media_type"`
		Data      string `json:"data"`
	} `json:"source"`
}

// ---- reading Codex

type cxCarryPayload struct {
	Type      string          `json:"type"`
	Role      string          `json:"role"`
	Name      string          `json:"name"`
	Arguments string          `json:"arguments"`
	Input     string          `json:"input"`
	CallID    string          `json:"call_id"`
	Output    json.RawMessage `json:"output"`
	Content   []struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		ImageURL string `json:"image_url"`
	} `json:"content"`
	Action struct {
		Command          []string `json:"command"`
		WorkingDirectory string   `json:"working_directory"`
	} `json:"action"`
	EncryptedContent   string            `json:"encrypted_content"`
	Message            string            `json:"message"`
	ReplacementHistory []json.RawMessage `json:"replacement_history"`
}

// codexContextTags are the tags Codex (0.172 and before) heads its own user
// messages with.
var codexContextTags = map[string]bool{
	"environment_context": true, "user_instructions": true, "skill": true,
	"user_shell_command": true, "turn_aborted": true, "subagent_notification": true,
	"agent_message_board_notification": true, "in-app-browser-context": true,
	"external_codex_apps_open_page": true,
}

// eachLine tells fn each line of a session file, a packed one unpacked.
func eachLine(path string, fn func([]byte)) error {
	f, err := openLines(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<16)
	for {
		b, err := r.ReadBytes('\n')
		if len(b) > 0 {
			fn(b)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// ---- writing

// ord is a JSON object whose fields are written in the order given, as the
// agent's own files have them (some readers look for a line's type near
// its start).
type ord []kv

type kv struct {
	k string
	v any
}
