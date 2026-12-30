package sessions

import (
	"encoding/json"
)

// Carrying a conversation over from and to Grok Build (@Crayon_CN on X).
//
// Read: chat_history.jsonl beside the session's updates, what Grok Build
// sends its model again when the session goes on. The user's words are
// what its <user_query> holds (the rest of such a line is Grok Build's own:
// the folder, its rules, the paths it saved pasted images under), with the
// images; a line with no prompt_index is its own context, as is a system or
// reasoning line. An answer's text, each tool call with its arguments and
// its tool_result. run_terminal_command is carried as a shell command. A
// tool's result says no error, so none is carried as one.
//
// Written: a new session folder, as Grok Build makes one
// (<grok dir>/sessions/<cwd, every byte but A-Z a-z 0-9 - . _ ~
// %-escaped>/<uuid v7>/), with the three files it and magpie need:
// summary.json (its id, cwd, title and current_model_id, without which
// `grok --resume` says the session doesn't exist), chat_history.jsonl,
// which it resumes from, and updates.jsonl, which its history view, and
// magpie's listing, read. No Grok system prompt or <user_info> is written:
// Grok Build puts its own in on resume. No turn_completed update is
// written, so nothing counts as spent. A shell command is its
// run_terminal_command call and result; any other call is the words the
// agent said. The model is the one Grok Build last went on with (the
// newest summary.json's current_model_id), else its config.toml's [models]
// default, else "default", which Grok Build takes as its own default.

// ---- reading Grok Build

type grokChatLine struct {
	Type            string          `json:"type"`
	Content         json.RawMessage `json:"content"`
	PromptIndex     *int            `json:"prompt_index"`
	SyntheticReason string          `json:"synthetic_reason"`
	ToolCalls       []struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"tool_calls"`
	ToolCallID string `json:"tool_call_id"`
}

type grokChatPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
	URL  string `json:"url"`
}

// ---- writing Grok Build
