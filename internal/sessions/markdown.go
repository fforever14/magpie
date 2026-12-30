package sessions

// A session's whole conversation as a Markdown file, to keep or to read
// elsewhere (#1276): what the Sessions page's Show conversation shows, read
// again from the agent's own file without the page's cuts.

// Kept is what of a conversation a Markdown file keeps.
type Kept int

const (
	// KeepAll keeps every part: thinking, tools and context too.
	KeepAll Kept = iota
	// KeepSaid keeps only what the user and the agent said to each other
	// (usrname1833 on Discord: an export to read the conversation, not
	// its work): their words and images, no thinking, tool call or
	// result, and nothing the agent put in itself.
	KeepSaid
)
