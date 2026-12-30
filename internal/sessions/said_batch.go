package sessions

import (
	"time"
)

// What is read of the sessions goes into the search's index several
// sessions at a time. A commit has FTS5 write what it holds as a segment
// of its own, merge it with those before it and wait for the disk, and
// with one a session that was two fifths of the CPU the first index took.

const (
	// saidBatchBytes is how many bytes of words are held before they are
	// written
	saidBatchBytes = 4 << 20
	// saidBatchTime is how long they are held at most, so that a search
	// made while the index is being filled finds what was just read
	saidBatchTime = 2 * time.Second
)

// saidWritten is what the index is given of one session.
type saidWritten struct {
	key, path, sig string
	upto           int64
	drop           bool       // what the index holds of it, another magpie's too, goes first
	chunks         []saidRead // its words, saidChunk of them in one
}

// saidSpan are the lines of a session's file from the byte lo to the one
// before hi; of no length for a session read whole (saidGrows).
type saidSpan struct{ lo, hi int64 }

// saidRead are the words of a row of the index, a space after each, and the
// lines they were read from.
type saidRead struct {
	words string
	at    saidSpan
}

// saidBatch are the sessions read and not written yet.
type saidBatch struct {
	db    saidConn
	wrote func(n int) // told how many sessions a write put in the index

	held  []saidWritten
	bytes int
	since time.Time // when the first of them was read
}

// saidWordSet are the words of a session read into the index, each once
// in a chunk. It is used again for the next session.
type saidWordSet struct {
	words  map[string]struct{}
	bytes  int // of the words, a space after each
	chunks []saidRead
	line   saidSpan // the one being read, its lineAt
	at     saidSpan // the lines the words gathered were read from
}
