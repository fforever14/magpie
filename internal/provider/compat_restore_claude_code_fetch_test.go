package provider

func endClaudeCodeFetch() {
	claudeCodeFetch.Lock()
	r := claudeCodeFetch.run
	claudeCodeFetch.run = nil
	claudeCodeFetch.Unlock()
	if r != nil {
		<-r.done
	}
}
