package sessions

import (
	"encoding/json"
)

// Carrying a conversation over from and to Pi and oh-my-pi (@Crayon_CN on
// X: every agent, both ways).
//
// Read: the branch the session is on, as Pi builds what it sends its model
// (buildContextEntries in Pi 1.7's session-manager.js, which omp 19's
// session-context.ts follows): from the last entry written back through
// each entry's parent; after a compaction, its summary in Pi's own words
// (COMPACTION_SUMMARY_PREFIX), then the entries it kept and what came after;
// a branch_summary in Pi's words too; a context_edit's replacement for the
// entry it edits. A user's words and images, the assistant's text and each
// toolCall with its toolResult; Pi's and omp's "bash" carried as a shell
// command. A `!command` the user ran (bashExecution) is what Pi tells the
// model of it. Reasoning, system and extension (custom_message) messages
// aren't carried.
//
// Written: a new session file where the agent keeps the folder's:
//   - Pi: <Pi dir>/sessions/--<cwd, / \ : as ->--/ (or the one folder the
//     user keeps them in), <time>_<uuid v7>.jsonl: the version-3 header,
//     then a message entry per line, each naming the one before it. The
//     assistant's lines say "<synthetic>" with no usage, so nothing counts
//     as spent; a model_change last names the model Pi's settings have
//     (the folder's .pi/settings.json, else its own), which Pi goes on
//     with, so it has no model of the carried lines to restore.
//   - omp: <omp sessions>/<the folder as omp names it>/, the same file
//     behind omp's 256-byte title line, and a header with the title. omp
//     passes over "<synthetic>" when it looks for a session's model, so it
//     goes on with its own default.
// A shell command is the agent's bash call and result; any other call is
// the words the agent said.

// Pi's words for a summary it gives its model (Pi 1.7 core/messages.js).
const (
	piCompactionPrefix = "The conversation history before this point was compacted into the following summary:\n\n<summary>\n"
	piCompactionSuffix = "\n</summary>"
	piBranchPrefix     = "The following is a summary of a branch that this conversation came back from:\n\n<summary>\n"
	piBranchSuffix     = "</summary>"
)

// ---- reading Pi and omp

type piCarryEntry struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	ParentID  string          `json:"parentId"`
	Timestamp string          `json:"timestamp"`
	Summary   string          `json:"summary"`          // compaction, branch_summary
	FirstKept string          `json:"firstKeptEntryId"` // compaction
	TargetID  string          `json:"targetId"`         // context_edit
	Replace   json.RawMessage `json:"replacement"`      // context_edit
	Message   *piCarryMessage `json:"message"`
}

type piCarryMessage struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content"`
	ToolCallID string          `json:"toolCallId"`
	IsError    bool            `json:"isError"`
	// a bashExecution's: the user's `!command`
	Command            string `json:"command"`
	Output             string `json:"output"`
	ExitCode           *int   `json:"exitCode"`
	Cancelled          bool   `json:"cancelled"`
	Truncated          bool   `json:"truncated"`
	ExcludeFromContext bool   `json:"excludeFromContext"`
}

type piCarryBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Data      string          `json:"data"`
	MimeType  string          `json:"mimeType"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// ---- writing Pi and omp
