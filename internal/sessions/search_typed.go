package sessions

// Searching only what the user typed (choco9527 on Discord, a team with
// ~12.7k gateway sessions): a word found in the system prompt, the history
// an agent sends again with every request, the model's replies, a tool's
// output or a call the agent made for itself (a compaction, a title, a
// guardian review) matched nearly every session. Here only the words the
// user wrote in each turn are looked at.

// UserWords is what the user said in a text an agent sent as theirs: ""
// for one the agent put in (an instruction file, a reminder, a skill's
// text, its environment), else the text without what the agent added to
// it. The gateway sets it to the reading its routing goes by (userWords),
// which sessions can't import; unset, a text is taken whole.
var UserWords func(string) string

// GatewayAside says whether a turn recorded without a Kind (before
// GatewayTurn.Kind was) is a call the agent made for itself, told by what
// it says: a compaction, Claude Code's auto mode check or AgentSummary.
// Set by the gateway, which knows those requests; unset, none is.
var GatewayAside func(GatewayTurn) bool

// notTyped are how a user text begins that the agent wrote: Claude Code's
// summary of a compacted conversation, and what it says round a command
// the user ran in it (the command itself, <command-name>, is theirs).
var notTyped = []string{
	"This session is being continued from a previous conversation",
	"<local-command-caveat>", "<local-command-stdout>", "<local-command-stderr>",
}
