package sessions

import (
	"errors"
)

// AgentNames, when set (the agent package sets it), is the names each
// agent goes by, by magpie's id for it: its name, and the others it is
// known by. AgentOf takes any of them for the id.
var AgentNames func() map[string][]string

// ErrUnknownAgent: an agent AgentOf doesn't know by what was typed.
var ErrUnknownAgent = errors.New("unknown agent")
