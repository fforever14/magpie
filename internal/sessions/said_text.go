package sessions

import (
	"errors"
)

// A search over every agent's sessions, and a session read, as text an
// agent reads: the sessions MCP server's search_sessions and
// read_session (cryingLiu on X) and `magpie sessions search` / `show`
// (yansheng1003 on X) both write it, each saying how to ask it for more
// in its own words (TextHow).

// TextHow is how the reader of a text asks for more, in the words of
// the tool or command that wrote it.
type TextHow struct {
	// More: how to ask for more hits ("ask for a higher limit, up to
	// 50"), told when fewer than Most were asked for
	More string
	// Most is the most hits one search gives: a search that found that
	// many is told to narrow itself (Narrow), never to ask for more. A
	// reply at the cap said "ask for a higher limit" (cryingLiu on X).
	Most int
	// Narrow: how to ask for fewer sessions ("an agent, days or more
	// words")
	Narrow string
	// Read: how to read a hit's session, a sentence
	Read string
	// From: how to read s on from message n
	From func(s Session, n int) string
	// Whole: how to read s from message n with each message whole, said
	// under a message cut to its first partMax characters
	Whole func(s Session, n int) string
}

const (
	// TextReadChars is how much of a session SessionText gives when not
	// told, and TextReadMost the most it gives
	TextReadChars = 20_000
	TextReadMost  = 100_000
	// textToolChars is what is shown of a tool's call or answer
	textToolChars = 400
	// textLead is how many messages before the found one a read with
	// find starts
	textLead = 3
)

// ReadAsk is what part of a session SessionText (and ReadTranscript)
// gives: from message From on when it was asked for, or, with Find, from
// a few messages before where those words were said; MaxChars of it at
// most; each message whole with Whole, else cut to its first partMax
// characters.
type ReadAsk struct {
	Find string
	From int
	// FromSet: From was asked for, 0 too, so it wins over Find. A 0
	// alone can't say it: --from 0 with --find read from the words
	// (#8103). A From over 0 counts as asked without it.
	FromSet  bool
	MaxChars int
	Whole    bool
}

// ErrNotSaid: a read asked to find words its session doesn't hold.
var ErrNotSaid = errors.New("not in the session")

// readHit is where a read with find found the words: the part's number,
// the part itself, whole, and the needle.
type readHit struct {
	n      int
	part   Part
	needle string
}
