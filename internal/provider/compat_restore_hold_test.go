package provider

import (
	"runtime"
	"strings"
)

func waiting() bool {
	buf := make([]byte, 1<<20)
	return strings.Contains(string(buf[:runtime.Stack(buf, true)]), "(*heldCall).wait")
}
