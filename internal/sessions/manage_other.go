//go:build !windows

package sessions

import (
	"syscall"
)

const crossDeviceErr = syscall.EXDEV
