package sessions

import (
	"encoding/json"
	"github.com/yetone/magpie/internal/appdir"
	"os"
	"path/filepath"
	"time"
)

// geminiTmpDir is where Gemini CLI keeps its chats.
func geminiTmpDir() string {
	home, _ := os.UserHomeDir()
	if custom := appdir.Getenv("GEMINI_CLI_HOME"); custom != "" {
		home = custom
	}
	return filepath.Join(home, ".gemini", "tmp")
}

type geminiTraceTool struct {
	ID, Name, Status string
	Timestamp        time.Time
	Args, Result     json.RawMessage
}
type geminiTraceMessage struct {
	ID, Type, Model string
	Timestamp       time.Time
	Content         json.RawMessage
	ToolCalls       []geminiTraceTool
	Tokens          *struct{ Input, Output, Cached, Thoughts int }
	prompt          bool
}
type geminiTraceState struct {
	session  string
	order    []string
	messages map[string]*geminiTraceMessage
}
