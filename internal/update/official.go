package update

import (
	"errors"
	"net/url"
	"strings"
)

// This build keeps the update machinery — the feed's signature checks, the
// staging, the sources and mirrors — for a self-hosted update server to be
// pointed at later (source.go, mirror.go, MAGPIE_UPDATE_FEED,
// MAGPIE_NOTES_FEED). It never asks the official ones: every request to
// usemagpie.ai or to the official releases on GitHub is refused before a
// connection is made, so no check, no What's new fetch and no download
// reaches them, whatever Settings' automatic updates say. A feed of the
// user's own works as before.

// ErrOfficialOff is what an ask of the official update hosts answers.
var ErrOfficialOff = errors.New("update checks are off in this build")

// OfficialOff reports whether the official update hosts are refused. They
// are; a build that serves its own feed again answers false here.
func OfficialOff() bool { return true }

// official is whether u asks one of the official update hosts: magpie's
// site, or the official releases and their files on GitHub. A
// self-hosted feed, mirror or release repository of the user's own is
// never one, on GitHub or anywhere else.
func official(rawurl string) bool {
	u, err := url.Parse(rawurl)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "usemagpie.ai", "www.usemagpie.ai":
		return true
	case "api.github.com", "github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com":
		return strings.Contains(strings.ToLower(u.Path), "yetone/magpie")
	}
	return false
}
