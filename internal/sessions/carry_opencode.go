package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/yetone/magpie/internal/lazyre"
	"github.com/yetone/magpie/internal/proc"
	"strings"
	"sync"
	"time"
)

// Carrying a conversation over from and to OpenCode (@Crayon_CN on X).
//
// Read: OpenCode 2's session_message rows in their order, or OpenCode 1's
// messages and parts (the database's or the storage folder's). A prompt's
// words and its pasted images (a file whose mime is an image, kept inline
// as base64), an answer's text, and a tool part's call with its state: the
// output its content says, or the error. The shell tool (shell in
// OpenCode 2, bash in 1) is carried as a shell command, its workdir with
// it; a `!` command the user ran (a "shell" row) too. A completed
// compaction stands for what came before it: its summary, as OpenCode
// replays it. Reasoning, synthetic and system rows (OpenCode's own words)
// and a skill's text stay behind.
//
// Written: OpenCode keeps its sessions in its database, written by OpenCode
// alone, so the conversation is handed to OpenCode's own importer,
// `opencode session import --standalone --directory <cwd> <file>`
// (OpenCode 2, packages/cli/src/commands/handlers/session/import.ts), in
// the form its export makes (packages/schema/src/session-transfer.ts): the
// session, then each message in order. The ids are new ones minted as
// OpenCode mints them (packages/schema/src/identifier.ts), as the importer
// turns away an id it has. A shell command is its shell tool's call and
// result; any other call is the words the agent said. No tokens or cost are
// written, so nothing counts as spent, and no model is set on the session,
// so OpenCode picks its own when it goes on.

// ---- reading OpenCode

type ocCarryTool struct {
	Type   string `json:"type"`
	Text   string `json:"text"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Tool   string `json:"tool"`   // OpenCode 1's name
	CallID string `json:"callID"` // OpenCode 1's id
	State  struct {
		Status  string          `json:"status"`
		Input   json.RawMessage `json:"input"`
		Output  string          `json:"output"` // OpenCode 1's
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Error json.RawMessage `json:"error"` // {type, message}, or OpenCode 1's string
	} `json:"state"`
	Synthetic bool `json:"synthetic"`
	Ignored   bool `json:"ignored"`
	// an OpenCode 1 file part
	Mime string `json:"mime"`
	URL  string `json:"url"`
}

// ---- writing OpenCode

// importOpenCode hands a session export to OpenCode's own importer, in
// the folder cwd, and says the id of the session it made. A var so tests
// can say.
var importOpenCode = func(cwd, file string) (string, error) {
	bin := proc.FindTool("opencode")
	if bin == "" {
		return "", errors.New("OpenCode isn't installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := proc.CommandContext(ctx, bin, "session", "import", "--standalone", "--directory", cwd, file)
	if dirOK(cwd) {
		cmd.Dir = cwd
	}
	out, err := cmd.CombinedOutput()
	if m := ocImported.FindSubmatch(out); m != nil {
		return string(m[1]), nil
	}
	said := strings.TrimSpace(ansiCodes.ReplaceAllString(string(out), ""))
	if len(said) > 400 {
		said = said[len(said)-400:]
	}
	if err != nil {
		return "", fmt.Errorf("OpenCode couldn't import the session: %v: %s", err, said)
	}
	return "", fmt.Errorf("OpenCode couldn't import the session: %s", said)
}

var (
	ocImported = lazyre.New(`Imported session:\s*(?:\x1b\[[0-9;]*m)*(ses_[0-9A-Za-z]+)`)
	ansiCodes  = lazyre.New(`\x1b\[[0-9;]*[A-Za-z]`)
)

// ocIDs mints ids as OpenCode does: a prefix, the time in milliseconds
// times 0x1000 plus a count, its low 48 bits as 12 hex digits (each bit
// turned over for a session's, so the newest sorts first), then 14
// random base62 characters.
type ocIDs struct {
	mu    sync.Mutex
	last  int64
	count int64
}
