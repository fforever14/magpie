package sessions

import (
	"testing"
)

// An agent that was uninstalled leaves its sessions behind: OpenCode's are
// rows in a database magpie only reads (_SekiBetu_ on X: after removing
// OpenCode, its sessions stayed listed with a Resume and no Delete). Two
// things follow from the command being gone. Resume is no longer offered:
// the line would fail. And the list may be cleared: magpie can't delete
// rows of a database the agent keeps, but it can stop listing them, which
// is what Forget does. The agent's own files are never touched, and Restore
// in the trash lists the session again.

// cliOf is the command each agent's sessions are resumed with, for the
// agents magpie can't move to the trash (Deletable) as well.
var cliOf = map[string]string{
	"claude": "claude", "codex": "codex", "opencode": "opencode", "pi": "pi",
	"cline": "cline", "qoder": "qodercli", "qoder-cn": "qoderclicn",
	"grok": "grok", "codebuddy": "codebuddy", "omp": "omp", "droid": "droid",
	"kimi": "kimi", "agy": "agy", "cursor": "cursor-agent", "hermes": "hermes",
}

// cliGone says whether an agent's command is not installed on this
// computer. An agent with no command of its own (an app) is never gone.
// A var so tests can say; a test run answers false.
var cliGone = func(agent string) bool { return !testing.Testing() && cliMissing(agent) }

// cliMissing is cliGone as this computer answers it: the command is found
// nowhere a terminal or the Agents page would find it (lookOK).
func cliMissing(agent string) bool {
	bin := cliOf[agent]
	return bin != "" && !lookOK(bin)
}
