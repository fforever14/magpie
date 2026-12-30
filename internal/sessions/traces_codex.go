package sessions

import (
	"encoding/json"
)

// A Codex model response's bodies come from the rollout's response items, the
// record of what the model was sent and what it returned. Each usage record
// closes one response: its input is the turn's prompt (base instructions,
// developer and user messages) and what came back since the previous
// response (tool results); its output is only what that response produced
// (assistant text and tool calls, with their call IDs). The UI's
// item_completed echoes of the same messages are not part of it.
type codexTranscript struct {
	prompt, fed, out []json.RawMessage
}

type codexChatMessage struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content,omitempty"`
	ToolCalls  []codexChatCall `json:"tool_calls,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
}

type codexChatCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}
