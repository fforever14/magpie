package provider

import (
	"github.com/yetone/magpie/internal/testenv"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func fakeCodex(t *testing.T, exit int) (out string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a shell script stands in for codex")
	}
	dir := t.TempDir()
	out = filepath.Join(dir, "out")
	script := "#!/bin/sh\n" +
		"echo \"$@\" > '" + out + ".args'\n" +
		"echo \"$CODEX_HOME\" > '" + out + ".home'\n" +
		"echo \"$HTTPS_PROXY\" > '" + out + ".proxy'\n" +
		"pwd -P > '" + out + ".cwd'\n" +
		"if [ -p /dev/stdin ]; then echo pipe; else echo other; fi > '" + out + ".stdin'\n" +
		"echo 'starting…'\n"
	if exit != 0 {
		script += "echo 'Error: background server socket is stale or unreachable' >&2\nexit " + string(rune('0'+exit)) + "\n"
	}
	exe := filepath.Join(dir, "codex")
	testenv.Program(t, exe, script)
	old, oldEnv, oldPath := codexExecutable, daemonLoginEnv, daemonLoginPath
	t.Cleanup(func() { codexExecutable, daemonLoginEnv, daemonLoginPath = old, oldEnv, oldPath })
	codexExecutable = func() string { return exe }
	// no login shell is asked
	daemonLoginEnv = func(string) string { return "" }
	daemonLoginPath = func() string { return "" }
	return out
}

func writeDaemonPID(t *testing.T, home, body string, at time.Time) string {
	t.Helper()
	p := filepath.Join(home, "app-server-daemon", "daemon.pid")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
	return p
}
