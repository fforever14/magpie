package sessions

import (
	"encoding/json"
)

type ocTracePart struct {
	ID, Type, Text, Name, Tool, CallID string
	Synthetic, Ignored                 bool
	Time                               struct{ Created, Ran, Completed int64 }
	State                              struct {
		Status                        string
		Input, Output, Content, Error json.RawMessage
		Time                          struct{ Start, End int64 }
	}
}
type ocTraceMessage struct {
	ID, Type, Role, ParentID, ModelID, ProviderID, Finish, Text string
	Model                                                       struct{ ID, ProviderID string }
	Time                                                        struct{ Created, Completed int64 }
	Tokens                                                      *struct {
		Input, Output, Reasoning int
		Cache                    struct{ Read, Write int }
	}
	Error   json.RawMessage
	Content []ocTracePart
}
