package library

import "github.com/yetone/magpie/internal/memory"

// SetMemoryDigest sets the published digest text and ticks agents for it,
// writing the digest into their instructions now, for sync tests.
func SetMemoryDigest(text string, agents []string) (*Result, error) {
	if _, _, err := memory.Save(memory.Input{Text: &text}, memory.FromUser, nil, nil); err != nil {
		return nil, err
	}
	if _, err := memory.Publish(); err != nil {
		return nil, err
	}
	return SetMemoryDigestAgents(agents)
}
