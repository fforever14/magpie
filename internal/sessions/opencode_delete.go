package sessions

import (
	"context"
	"fmt"
	"github.com/yetone/magpie/internal/proc"
	"strings"
	"time"
)

// OpenCode keeps its sessions in its SQLite database (opencode.db), which
// OpenCode's background service may hold open. Rather than deleting rows from
// that database behind OpenCode's back, magpie asks OpenCode's own CLI
// (`opencode session delete <id>`) to remove the session and its child
// sessions (chen1plus94 on X). Because the CLI deletes rows in place,
// OpenCode deletion is permanent (not moved to magpie's trash); call numbers
// are still saved in kept-calls first so Usage keeps what the session spent.

var (
	openCodeDeleteTimeout = 30 * time.Second
	findOpenCodeBin       = func() string { return proc.FindTool("opencode") }
	runOpenCodeDelete     = execOpenCodeDelete
)

func execOpenCodeDelete(ctx context.Context, bin, id string) error {
	cmd := proc.CommandContext(ctx, bin, "session", "delete", id)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	msg := strings.TrimSpace(string(out))
	if msg == "" {
		return fmt.Errorf("opencode session delete: %w", err)
	}
	return fmt.Errorf("opencode session delete: %s", msg)
}
