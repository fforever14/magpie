package gui

import (
	"context"
	"errors"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/update"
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
