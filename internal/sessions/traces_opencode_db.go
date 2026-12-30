package sessions

// These connections belong to the trace reader, not the Sessions listing cache.
// Updates are read in timestamp/ID order in bounded batches; large histories
// neither hold storeMu nor force the entire conversation to be re-exported.
type ocTraceState struct {
	messages      map[string]ocTraceMessage
	order         []string
	bytes         int
	sizes         map[string]int
	message, part ocTracePosition
	turns         map[string]TraceSpan
	v2            bool
}
type ocTracePosition struct {
	at int64
	id string
}
