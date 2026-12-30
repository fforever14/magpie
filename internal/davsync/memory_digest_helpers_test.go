package davsync

import (
	"github.com/yetone/magpie/internal/library"
	"github.com/yetone/magpie/internal/memory"
)

// setMemoryDigest publishes text and ticks agents for the digest through
// the production memory and Library entries.
func setMemoryDigest(text string, agents []string) error {
	if _, _, err := memory.Save(memory.Input{Text: &text}, memory.FromUser, nil, nil); err != nil {
		return err
	}
	if _, err := memory.Publish(); err != nil {
		return err
	}
	_, err := library.SetMemoryDigestAgents(agents)
	return err
}
