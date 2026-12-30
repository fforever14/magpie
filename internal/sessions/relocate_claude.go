package sessions

import (
	"io/fs"
	"strings"
	"time"
	"unicode/utf16"
)

// ClaudeRelocation moves an entire project within one Claude Code config
// directory. Token is the preview's fingerprint; an empty token only previews.
type ClaudeRelocation struct {
	From  string `json:"from"`
	To    string `json:"to"`
	WSL   string `json:"wsl,omitempty"`
	Token string `json:"token,omitempty"`
}

type ClaudeRelocationResult struct {
	From     string `json:"from"`
	To       string `json:"to"`
	WSL      string `json:"wsl,omitempty"`
	Sessions int    `json:"sessions"`
	Files    int    `json:"files"`
	Bytes    int64  `json:"bytes"`
	Token    string `json:"token"`
	Backup   string `json:"backup,omitempty"`
}

// claudeSlug is p as Claude Code names a project folder after it, before it
// cuts a long one: each UTF-16 unit that isn't a letter or digit is "-".
func claudeSlug(p string) string {
	var b strings.Builder
	for _, c := range utf16.Encode([]rune(p)) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			b.WriteByte(byte(c))
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

type relocationFile struct {
	name string
	mod  time.Time
	mode fs.FileMode
}
