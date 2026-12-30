package gui

import (
	"context"
	"errors"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/update"
	"time"
)

// updateAsked answers provider.RemoteUpdatePath: another magpie using
// this one as its Remote magpie updated to want (nnlrl_75403 on Discord).
// This build puts no update in from the official releases (update's
// OfficialOff), so it answers off whatever is asked: nothing is
// downloaded, nothing restarts, and a Remote magpie's row says why.
func (u *updater) updateAsked(want string) provider.RemoteUpdate {
	_ = want
	return provider.RemoteUpdate{State: "off"}
}

// disabledUpdate is what the push paths answer while the official
// releases are out of reach.
var disabledUpdate = provider.RemoteUpdate{State: "off"}

// PushAsset is the release file an update pushed to this magpie must be
// (gateway's update_push.go), or why it takes none, as updateAsked says
// it. This build takes none.
func (u *updater) PushAsset() (string, provider.RemoteUpdate) {
	return "", disabledUpdate
}

// TakePush puts in rel, pushed to this magpie. This build takes none: the
// official update hosts are refused, and nothing of them is staged or
// restarted into.
func (u *updater) TakePush(ctx context.Context, rel *update.Release) error {
	_ = ctx
	_ = rel
	return errors.New("updates are off in this build")
}

// remoteUpdateJSON is a Remote magpie's row's word on its last ask to
// update (provider.UpdateRemotes): Say on the row, Tip over it, each an
// English key the page translates with the rest as its values.
type remoteUpdateJSON struct {
	Say     string `json:"say"`
	Tip     string `json:"tip"`
	V       string `json:"v,omitempty"`
	Manager string `json:"manager,omitempty"`
	Cmd     string `json:"cmd,omitempty"`
	Image   string `json:"image,omitempty"`
}

// remoteUpdateNote is what the Remote magpie id's row says of its last
// ask to update, nil when nothing: one that is current, or not asked.
func remoteUpdateNote(id string, now time.Time) *remoteUpdateJSON {
	u, ok := provider.RemoteUpdateOf(id, now)
	if !ok {
		return nil
	}
	j := &remoteUpdateJSON{Say: "can't update itself", V: u.Version, Manager: u.Manager, Cmd: u.Command}
	switch u.State {
	case "updating":
		j.Say, j.Tip = "updating to {v}", "This magpie updated, so that one was asked to update to {v} too. It restarts into it once nothing is in flight."
	case "pushed":
		j.Say, j.Tip = "updating to {v}", "An update to {v} was pushed from here. It restarts into it once nothing is in flight."
	case "off":
		j.Say, j.Tip = "automatic updates off", "Automatic updates are turned off on that computer, so it stays on its version."
	case "old":
		j.Say, j.Tip = "update it there", "That magpie is too old to be updated from here: update it on that computer once."
	case "refused":
		j.Say, j.Tip = "update it there", "Updating it from here takes a gateway key with full access there; this provider's key is read-only or held."
	default:
		switch u.Why {
		case "container":
			j.Tip = "It runs in a container: pull the image of {v} (docker pull {image}) and recreate the container from it."
			j.Image = update.Image(u.Version)
		case "package":
			j.Tip = "{manager} installed it there: update it with {manager}."
			if u.Command != "" {
				j.Tip = "{manager} installed it there: update it with {cmd}"
			}
		case "source":
			j.Tip = "It was built from source: update it the way it was built."
		default:
			j.Tip = "magpie can't replace itself where it runs on that computer: update it there."
		}
	}
	return j
}
