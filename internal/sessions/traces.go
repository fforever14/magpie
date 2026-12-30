package sessions

import (
	"os"
	"time"
)

// Agent trace readers are separate from the usage/listing cache: they retain
// just an incremental cursor and the active interaction, never session titles
// or completed conversations. They don't send data themselves.

// TraceSpan is a recorded agent operation, model response, or tool execution.
type TraceSpan struct {
	Agent, Session, Turn, ID, Parent, Name, Kind, Model, Provider, Served string
	Start, End                                                            time.Time
	Input, Output                                                         string
	Tokens                                                                Tokens
	Reasoning                                                             int
	Error, Inferred                                                       bool
	Update                                                                bool
	Pending                                                               bool // ancestry only; export the root when the interaction finishes
}

type traceTurn struct {
	id                   string
	start, last          time.Time
	input, output, model string
	failed, completed    bool
	finishAfter          time.Time
	codex                codexTranscript
}

// Allow a timing extension to append its final event across reader polls.
// Plain Pi still finishes on the next regular (two-second) poll.
const piTimingGrace = time.Second

type traceCursor struct {
	info                     os.FileInfo
	offset                   int64
	size                     int64
	mod                      time.Time
	agent, session, provider string
	scope                    string
	turns                    map[string]*traceTurn
	current                  string
	tools                    map[string]TraceSpan
	parents                  map[string]string
	claudeMessage            *claudeTraceMessage
	codexBase                string // Codex base instructions, kept only with bodies
}

// TraceReader follows supported local agent stores modified since activation.
// Existing lines establish ancestry, but events older than Since aren't emitted.
// Deterministic IDs make resumed rollouts and copied session branches idempotent.
type TraceReader struct {
	visible    []TraceSession
	identities *TraceSessionIndex
	Since      time.Time
	files      map[string]*traceCursor
	snapshots  map[string]*traceSnapshot
	ocStamp    [4]int64
	ocPending  bool
	ocInfo     os.FileInfo
	ocNext     int
}
