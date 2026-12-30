// Package sessions stands for the sessions feature that was: reading,
// searching, resuming and exporting the agents' past conversations. Its
// page is gone, but the gateway still records conversations while
// Settings asks it to, and that keeps the plugin on.
package sessions

import (
	"github.com/yetone/magpie/internal/pluginrt"
	"github.com/yetone/magpie/internal/settings"
)

func init() {
	pluginrt.Register(pluginrt.Manifest{
		ID: "sessions", API: "^1",
		Name: "Sessions", Sub: "Your agents' past conversations: read, search, resume and export them",
		One: "Recording gateway conversations", Many: "Recording gateway conversations",
		InUse: func() (int, error) {
			s, err := settings.LoadChecked()
			if err != nil {
				return 0, err
			}
			if s.GatewayConversations {
				return 1, nil
			}
			return 0, nil
		},
	})
}
