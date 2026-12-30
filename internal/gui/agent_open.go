package gui

import (
	"encoding/json"
	"errors"
	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/lazyre"
	"github.com/yetone/magpie/internal/proc"
	"github.com/yetone/magpie/internal/sessions"
	"github.com/yetone/magpie/internal/settings"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// The Agents list's row menu: opening an agent in a terminal (or Codex in
// its desktop app), and showing its settings file.

// agentOpenRoutes serve the row menu's Open and Show settings file. The
// command is made here from the agent as detected (agentCommand), and the
// page sends only its id.
func agentOpenRoutes(mux *http.ServeMux, w Windows) {
	// agents/open opens Terminal on an agent of the Agents list.
	mux.HandleFunc("POST /api/agents/open", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Agent string
			// Terminal asks for the terminal even where Codex otherwise
			// opens the app (the row menu's Open in terminal)
			Terminal bool
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if in.Agent == "codex" && !in.Terminal && codexOpensApp() {
			if isWeb(w) {
				fail(rw, errors.New("opening an app is only for the desktop app"))
				return
			}
			if err := codexAppOpener(r.Context()); err != nil {
				fail(rw, err)
				return
			}
			rw.WriteHeader(http.StatusNoContent)
			return
		}
		if !terminalHere() || isWeb(w) {
			fail(rw, errors.New("opening a terminal is only for the desktop app"))
			return
		}
		run, name := "", ""
		for _, a := range agent.Detected() {
			if a.ID == in.Agent {
				run, name = agentCommand(a), a.Name
			}
		}
		if run == "" {
			fail(rw, errors.New("no command starts this agent"))
			return
		}
		if err := agentTerminal(run, name, settings.Shared().SessionTerminal); err != nil {
			fail(rw, err)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
	// agents/reveal shows an agent's settings file, the one magpie writes,
	// in the file manager, from its row's menu (InkCoalW on X: its whole
	// file at hand, as CC Switch has it). The path is the agent's as
	// detected, never one the page names.
	mux.HandleFunc("POST /api/agents/reveal", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Agent string
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if isWeb(w) {
			fail(rw, errors.New("showing a file is only for the desktop app"))
			return
		}
		path := ""
		for _, a := range agent.Detected() {
			if a.ID == in.Agent {
				path = a.Path
			}
		}
		if path == "" {
			fail(rw, errors.New("no settings file for this agent"))
			return
		}
		if _, e := os.Stat(path); e == nil {
			if err := revealIn(w, path); err != nil {
				fail(rw, err)
				return
			}
			rw.WriteHeader(http.StatusNoContent)
			return
		}
		if err := w.OpenFolder(filepath.Dir(path)); err != nil {
			fail(rw, err)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
}

// agentCommand is the line that starts a, as detected: its launch line, or
// its program, as the user would type it.
func agentCommand(a *agent.Agent) string {
	launch := ""
	if a.Launch != nil {
		launch = a.Launch()
	}
	return agentLine(a, launch, runtime.GOOS)
}

// codexOpensApp says whether Codex opens in the desktop app:
// the app where one is installed, unless the setting codexOpen asks for the
// terminal (Yink88564391 on X).
func codexOpensApp() bool {
	return settings.Shared().CodexOpen != "terminal" && codexAppInstalled()
}

// codexAppInstalled and codexAppOpener are the agent package's, vars so a
// test doesn't open a real app.
var (
	codexAppInstalled = agent.CodexAppInstalled
	codexAppOpener    = agent.OpenCodexApp
)

// agentLine is agentCommand with a's Launch already asked, for goos.
func agentLine(a *agent.Agent, launch, goos string) string {
	if a.WSL != "" {
		if goos != "windows" || !plainBin.MatchString(a.Bin) {
			return ""
		}
		if launch == "" {
			launch = a.Bin
		}
		// a double quote in it, as in a model's name or round a control
		// character, would end the word it is in as PowerShell hands it to
		// wsl.exe
		run := proc.ShellQuote(launch)
		if strings.Contains(run, `"`) {
			return ""
		}
		ps := proc.PowerShellQuote
		return "wsl.exe -d " + ps(a.WSL) + " -e sh -lc " + ps(`exec "${SHELL:-sh}" -lic `+run)
	}
	if launch != "" {
		return launch
	}
	if dir, bin := a.ClaudeFolder(); dir != "" {
		home, _ := os.UserHomeDir()
		return claudeFolderLine(dir, bin, home, goos)
	}
	if bin := a.BinPath(); bin != "" {
		if goos == "windows" {
			return "& " + proc.PowerShellQuote(bin)
		}
		return proc.ShellQuote(bin)
	}
	return ""
}

// claudeFolderLine starts claude, bin, on the Claude Code config folder
// dir, as the user would type it in goos's terminal.
func claudeFolderLine(dir, bin, home, goos string) string {
	return sessions.ClaudeFolderLine(dir, bin, home, goos)
}

// plainBin is a program name a distro's shell takes as it is.
var plainBin = lazyre.New(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)

// agentTerminal is openTerminal, a var so a test opens no terminal.
var agentTerminal = openTerminal

// openTerminal runs a command in the chosen terminal, the shell left open
// when the agent quits: on Windows and Linux as terminal_open.go says.
func openTerminal(command, label, choice string) error {
	switch runtime.GOOS {
	case "windows":
		return openWinTerminal(command, choice)
	case "linux":
		return openLinuxTerminal(command, choice)
	}
	return openMacTerminal(command, label, choice)
}

// openMacTerminal runs a command in the chosen Mac terminal through a
// .command file, as it would open from Finder: no Automation consent; in
// Rex, through its CLI, in a tab labelled label (terminal_rex.go).
func openMacTerminal(command, label, choice string) error {
	var found terminalDiscovery
	if choice != terminalBundleID {
		var err error
		// the system default falls back to Terminal when nothing is found
		if found, err = discoverTerminals(); err != nil && choice != "" && choice != "system" {
			return err
		}
	}
	if choice == rexBundleID {
		for _, app := range found.Apps {
			if app.ID == rexBundleID {
				return openInRex(app.Path, command, label)
			}
		}
	}
	args, err := terminalOpenArgs(choice, found)
	if err != nil {
		return err
	}
	f, err := appdir.CreateTemp("", "magpie-resume-*.command")
	if err != nil {
		return err
	}
	script := "#!/bin/sh\n" + command + "\nexec \"${SHELL:-/bin/zsh}\" -l\n"
	_, err = f.WriteString(script)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0o700)
	}
	if err != nil {
		os.Remove(f.Name())
		return err
	}
	args = append(args, f.Name())
	if err := proc.Command("open", args...).Run(); err != nil {
		os.Remove(f.Name())
		return err
	}
	// Terminal has read it long before
	time.AfterFunc(time.Minute, func() { os.Remove(f.Name()) })
	return nil
}
