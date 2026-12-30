// Package cli is magpie's command line: the daemon, the web page, and the
// internal commands agents and magpie's own GUI start (the root's main.go
// only calls Main).
package cli

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/androiddns"
	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/applog"
	"github.com/yetone/magpie/internal/backup"
	"github.com/yetone/magpie/internal/browsermcp"
	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/ccswitchlink"
	"github.com/yetone/magpie/internal/claudecode"
	"github.com/yetone/magpie/internal/claudetui"
	"github.com/yetone/magpie/internal/coderun"
	"github.com/yetone/magpie/internal/codexrelay"
	"github.com/yetone/magpie/internal/daemon"
	"github.com/yetone/magpie/internal/davsync"
	"github.com/yetone/magpie/internal/fasttools"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/gui"
	"github.com/yetone/magpie/internal/imagemcp"
	"github.com/yetone/magpie/internal/library"
	"github.com/yetone/magpie/internal/netproxy"
	"github.com/yetone/magpie/internal/notices"
	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/pluginrt"
	"github.com/yetone/magpie/internal/proc"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/sessions"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/skydive"
	"github.com/yetone/magpie/internal/termsafe"
	fmt "github.com/yetone/magpie/internal/termsafe/termfmt"
	"github.com/yetone/magpie/internal/tuihelper"
	"github.com/yetone/magpie/internal/tuitools"
	// the settings MCP server's tools (gateway.SettingsMCP)
	_ "github.com/yetone/magpie/internal/settingsmcp"
	"github.com/yetone/magpie/internal/update"
	stats "github.com/yetone/magpie/internal/usage"
)

// exitError is an error with an exit code of its own (quota wait said
// which; nothing says one now, and the type stays for run's errors.As).
type exitError struct{ code int }

func (e exitError) Error() string { return "" }

// version is the root main package's, set at build time
// (-ldflags "-X main.version=…") and handed over by Main.
var version = "dev"

const usage = `magpie — one place to pick every agent's model

  magpie                          open the app: a window plus a menu bar icon
  magpie daemon [install|uninstall|start|stop|restart|status]
                                  the gateway, in the background: bare, it serves
                                  in the foreground (what the service runs);
                                  install makes it a service of yours, from boot
                                  or login and started again when it stops
                                  (systemd --user on Linux, launchd on the Mac)
  magpie daemon install [--web] [--lan] [--addr host:port] [--no-web] [--tls-cert <file> --tls-key <file>|--no-tls]
                                  --web: the service serves magpie web's page too, with a key kept across restarts
  magpie daemon web [on|off] [--lan] [--addr host:port]
                                  the service's page: its link, or turn it on or off
  magpie web [--addr host:port] [--lan] [--no-open] [--gateway] [--tls-cert <file> --tls-key <file>]
                                  the app's window in a browser, with the gateway (no desktop needed: WSL, a server over SSH)
                                  a new key each run, signed in until the next; MAGPIE_WEB_KEY (16+ letters, digits, - . _ ~) keeps one, signed in for 400 days
                                  behind a reverse proxy, MAGPIE_WEB_URL=https://<the page there> prints the link through it
                                  --gateway: gateway mode, no Agents or Library (on by itself with no agents here; Settings › General turns it off)
                                  --tls-cert/--tls-key: the page and the gateway over https:// to other computers
  magpie stop                     stop the service magpie daemon runs
`

var (
	bold  = lipgloss.NewStyle().Bold(true)
	muted = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#8B8F98", Dark: "#7C8290"})
	faint = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#C4C7CE", Dark: "#4A4F5A"})
	green = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#0F9D58", Dark: "#7EE2A8"})
	amber = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#F5A623"})
)

// Main runs magpie with os.Args, at the version the build was stamped with.
func Main(v string) {
	version, catalog.Build = v, v
	log.SetOutput(applog.Stderr())
	// before anything looks a name up: on Android, Go's resolver finds no
	// resolv.conf and asks this machine's port 53, where nothing answers
	// (#2872)
	androiddns.Install()
	if coderun.Helping() {
		// internal: a run_code script, in a process of its own; it reads
		// and writes no file of magpie's
		os.Exit(coderun.Main())
	}
	if len(os.Args) > 1 && os.Args[1] == skydive.EngineCommand {
		// internal: the engine of a Skydive session, which the app starts
		// (skydive.Client). It needs none of magpie's files or settings
		os.Exit(skydive.Main())
	}
	if len(os.Args) > 1 && os.Args[1] == tuihelper.Command {
		// internal: a plugin's terminal for an agent's interactive mode. It
		// runs before magpie reads its environment: the plugin starts it
		// with the agent's HOME (an account's own), where magpie has no
		// folders and makes none
		if err := tuihelper.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "magpie:", termsafe.Text(err.Error()))
			os.Exit(1)
		}
		os.Exit(0)
	}
	if len(os.Args) > 1 && os.Args[1] == tuitools.Command {
		// internal: the tool server an agent a plugin drives starts (the
		// MCP server tui-helper names). Like the helper, it runs with the
		// agent's HOME, where magpie makes nothing
		if err := tuitools.RunMCP(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "magpie:", termsafe.Text(err.Error()))
			os.Exit(1)
		}
		os.Exit(0)
	}
	// before anything reads or writes a file: no home, or a relative one,
	// would put the agents' configs and magpie's keys under the working
	// folder. What needs no file still answers (magpie version in a
	// container or a script without HOME): run makes magpie's folders first.
	ignored, err := appdir.CheckEnv()
	if err != nil {
		if len(os.Args) > 1 {
			switch os.Args[1] {
			case "-v", "--version", "version":
				fmt.Println("magpie", version)
				return
			case "-h", "--help", "help":
				fmt.Print(usage)
				return
			case "licenses":
				fmt.Print(notices.Text)
				return
			}
		}
		fmt.Fprintln(os.Stderr, "magpie:", err)
		os.Exit(1)
	}
	// moved to a disk that isn't connected: never an empty magpie in its place
	unreachableStop(os.Args[1:])
	slices.Sort(ignored)
	for _, v := range ignored {
		fmt.Fprintf(os.Stderr, "magpie: ignoring %s: not an absolute path (the programs magpie starts still get it)\n", v)
	}
	if provider.TookOpenedURL(os.Args[1:]) {
		// Claude Code, signing in for magpie, handed over the page to open
		return
	}
	endProbesOnSignal()
	gateway.Version = version
	plugin.MagpieVersion = version
	netproxy.Install()
	update.GUI = hasGUI
	err = run(os.Args[1:])
	proc.EndProbes() // a CLI still being asked something isn't left to init
	sessions.Saved() // the session index kept, for the next run
	if err != nil {
		// a command with exit codes of its own (quota wait) says which
		code := 1
		var e exitError
		if errors.As(err, &e) {
			code = e.code
		}
		if msg := err.Error(); msg != "" {
			fmt.Fprintln(os.Stderr, "magpie:", termsafe.Text(msg))
		}
		exit(code)
	}
	exit(0)
}

// exit ends magpie with code, every plugin host it started ended and
// waited for first: a host whose stdin closes leaves only once its calls
// are answered, and one still asking a browser-backed plugin for its
// models outlived the command that started it, its Chrome profiles held
// (#7146).
func exit(code int) {
	endHosts()
	provider.FlushQuotaHistory()                    // readings a command noted, not yet written
	provider.FlushServed()                          // and the answers a gateway it ran noted
	provider.FlushClientShapes()                    // and the headers its agents' requests went with
	applog.Ended(fmt.Sprintf("exit code %d", code)) // the app's run, when this is one
	endProcess(code)
}

// syncAgentsOnChange sets what a catalog change (a provider or group
// saved, a vendor's list fetched anew) does: the model lists agents keep
// in files of their own are brought up to date behind the save, which
// answers without waiting for every agent's files to be written (on
// Windows, half a second for each one another program holds open).
func syncAgentsOnChange() { catalog.Changed = agent.SyncCatalogSoon }

// startUp brings the files magpie and its agents keep up to what this
// magpie reads, before a command that may read them; a var so a test can
// tell it ran.
var startUp = func() {
	// started by an update, the magpie it replaces goes first: the moves
	// below write the files it may still be writing
	update.AwaitPredecessor()
	makeDirs()
	settings.Migrate()
	// every built-in plugin starts on (plugins.yml), on a new install too
	if _, err := pluginrt.Settle(); err != nil {
		fmt.Fprintf(os.Stderr, "magpie: plugins.yml: %v\n", err)
	}
	// the folder is there now: no other account may open it
	appdir.KeepPrivate()
	// nor put another program in this one's place
	update.KeepProgram()
	if _, err := pluginrt.Refresh(); err != nil {
		fmt.Fprintf(os.Stderr, "magpie: plugins.yml: %v\n", err)
	}
	// a vendor's keys saved a provider each ("NVIDIA #001"…) are one
	// provider with those keys, before anything lists them
	if _, err := provider.FoldCopies(); err != nil {
		fmt.Fprintf(os.Stderr, "magpie: providers.json: %v\n", err)
	}
	// what was picked by a provider's id before it was renamed or folded
	// names it by the one it has now (#8934)
	if err := provider.HealRenamed(); err != nil {
		fmt.Fprintf(os.Stderr, "magpie: renamed providers: %v\n", err)
	}
	// Settings' search fetch, which turned DeepSeek's native web tools on
	// before they had a switch of their own, turns that switch on once
	// (#9689)
	if _, err := provider.CarryNativeFetch(); err != nil {
		fmt.Fprintf(os.Stderr, "magpie: DeepSeek web fetch: %v\n", err)
	}
	// the providers and settings read once for every agent's fields, which
	// the moves below look at (a write among them reads them again)
	release := provider.Hold()
	agent.RenameLegacy()
	agent.MoveCursorEfforts()
	agent.MoveAntigravityEfforts()
	agent.MoveOffAccountIDs()
	release()
}

// servesPages is whether magpie run with args serves plugins' pages,
// and so runs the services they talk to (plugin.ServePages): the app,
// web and the daemon do; a command that does its work and ends doesn't.
// tray, app, gui, panel and -Embedding are the GUI's own relaunch modes
// (at login, from an update, a notification on Windows), not commands of
// the user's; serve is the alias a service installed by a magpie of
// before still runs.
func servesPages(args []string) bool {
	if len(args) == 0 {
		return true
	}
	if strings.HasPrefix(strings.ToLower(args[0]), "magpie:") {
		return hasGUI
	}
	switch args[0] {
	case "web", "daemon", "serve", "tray", "app", "gui", "panel", "-Embedding":
		return true
	}
	return false
}

func run(args []string) error {
	// a command that saved a provider or a group ends with the agents'
	// files written, which its save no longer waits for; and a test's run
	// leaves catalog.Changed as it found it
	was := catalog.Changed
	// a command that does its work and ends asks no plugin for its list
	// in the background: that ask started a plugin host the command left
	// behind as it exited, beside the running gateway's (#7146)
	listed := plugin.ListInBackground(servesPages(args))
	// nor does it leave a new catalog's prices to be asked behind it
	aside := stats.PricesAside(servesPages(args))
	defer func() {
		agent.SyncCatalogSettled()
		// nor does it end while a plugin is being taken out of an agent's
		// own plugins, or put there, behind it (library.Settled)
		if !servesPages(args) {
			for _, p := range library.Settled() {
				fmt.Fprintln(os.Stderr, amber.Render("!"), p.Agent, muted.Render(p.What+":"), p.Error)
			}
		}
		catalog.Changed = was
		plugin.ListInBackground(listed)
		stats.PricesAside(aside)
	}()
	// claude-magpie (claude_launch_cli.go): every argument after run is
	// claude's, --help too
	if ok, err := claudeLaunchCmd(args); ok {
		return err
	}
	// what a shell's agy, or another agent's function, runs
	// (start_cli.go): every argument after run is the agent's, --help
	// too, and nothing is moved or started first
	if ok, err := startCmd(args); ok {
		return err
	}
	// Claude Magpie.app (claude_desktop_launch_cli.go), --help too
	if ok, err := claudeDesktopLaunchCmd(args); ok {
		return err
	}
	if len(args) > 0 {
		switch args[0] {
		case "-v", "--version", "version":
			fmt.Println("magpie", version)
			return nil
		case "-h", "--help", "help":
			fmt.Print(usage)
			return nil
		case "licenses":
			fmt.Print(notices.Text)
			return nil
		}
	}
	// a ccswitch:// link an older magpie's claim on CC Switch's scheme
	// handed over (Windows, Linux): CC Switch opens it and has its scheme
	// back (ccswitchlink), and nothing here is read, moved or started
	if len(args) > 0 && ccswitchlink.Is(args[0]) {
		return ccswitchlink.Forward(args[0])
	}
	if len(args) > 0 && args[0] == "healthcheck" {
		return healthcheck(args[1:]) // every few seconds in a container: nothing else
	}
	// what an agent starts for each session or message talks to the
	// running gateway and nothing else: the moves below list every
	// provider and account, which starts the plugin host and asks claude,
	// cursor-agent and devin who is signed in — five processes and a
	// Claude /usage for each Claude Code session's image MCP (#3318)
	if len(args) > 0 {
		switch args[0] {
		case "mcp":
			// One P: an MCP server an agent starts relays its lines to the
			// gateway and waits on it, not on a core. Each agent session
			// starts five or more, and on a P a core (GOMAXPROCS's
			// default) each kept idle Ps' threads: on a test Mac with 18
			// cores an idle one ran 13-15 threads and 18-19 MB of
			// footprint, on one P 6-7 threads and 16 MB.
			runtime.GOMAXPROCS(1)
			if len(args) > 1 && args[1] == "browser" {
				return browsermcp.Run(args[2:])
			}
			if len(args) > 1 && args[1] == "search" {
				return browsermcp.RunSearch(args[2:])
			}
			if len(args) > 1 && args[1] == "vision" {
				return browsermcp.RunVision(args[2:])
			}
			if len(args) > 1 && args[1] == "memory" {
				return browsermcp.RunMemory(args[2:])
			}
			if len(args) > 1 && args[1] == "artifacts" {
				return browsermcp.RunArtifacts(args[2:])
			}
			if len(args) > 1 && args[1] == "settings" {
				return browsermcp.RunSettings(args[2:])
			}
			if len(args) > 1 && args[1] == "mailbox" {
				return browsermcp.RunMailbox(args[2:])
			}
			if len(args) > 1 && args[1] == "hub" {
				return browsermcp.RunHub(args[2:])
			}
			return imagemcp.Run(args[1:])
		case "fast-tools": // what Antigravity's fast-tools plugin starts: its MCP server and SessionStart hook
			return fasttools.Run(args[1:])
		case "claude-mcp-helper": // internal: stdio MCP subprocess spawned by Claude Code
			return tuitools.RunMCP(args[1:])
		case claudetui.Command: // internal: Claude Code's interactive mode for the bridge
			// it ends its Claude Code and removes its files on SIGINT,
			// SIGTERM and SIGHUP itself: magpie dying of the signal first
			// left them behind
			leaveSignals()
			return claudetui.Run(args[1:])
		case claudetui.StatusCommand: // internal: the status line of the bridge's Claude Code
			return claudetui.RunStatus(args[1:])
		case "statusline":
			return statuslineCmd(args)
		case codexrelay.Command: // internal: what a quitting magpie leaves for Codex's open threads
			return codexrelay.Main(args[1:], gateway.CodexRelay())
		case agent.DryRunArg:
			// internal, from the app's Agents page: an agent disconnected
			// on a copy of its files under a temporary home, for it to
			// show what disconnecting changes (agent.DisconnectPreview)
			if len(args) > 1 {
				return agent.DryRun(args[1])
			}
		case "data": // where magpie's files are, and moving them: before anything is made in them
			return dataCmd(args[1:])
		case "uninstall":
			// what the app starts as it quits from Settings › Uninstall
			// magpie: nothing is made again before its folders go
			if len(args) > 1 && args[1] == "--data-after" {
				return uninstallData(args[2:])
			}
		}
	}
	// the daemon, started beside another magpie serving the gateway (the
	// app, the copy an update left) waits for the port before it moves
	// or starts anything, rather than doing it all to fail to bind (#4938)
	// the old bare `serve` a service of before still runs waits the same
	// way: a GUI holding the port is waited for, not bound against
	if len(args) > 0 && args[0] == "daemon" && len(args) == 1 || len(args) > 0 && args[0] == "daemon" && plainServe(args[1:]) ||
		len(args) > 0 && args[0] == "serve" && plainServe(args[1:]) {
		from := serveProgram()
		awaitGatewayFree(gatewayFreeEvery)
		if from.updatedWaiting() {
			return nil
		}
	}
	// a command that serves no pages starts a plugin host beside the
	// app's, whose page services it leaves to the app (#5187)
	plugin.ServePages(servesPages(args))
	// the app started again to move magpie's folders (Settings › General)
	if servesPages(args) {
		movePending()
	}
	startUp()
	// a provider added, edited or removed, or a list fetched anew, reaches
	// the model lists agents keep in files of their own, behind the save
	// that changed it (agent.SyncCatalogSoon)
	syncAgentsOnChange()
	// a model Claude Code names that magpie doesn't serve goes to the one
	// it is set to use for that tier
	gateway.StandIn = agent.StandIn
	// Claude Desktop's inferenceModels brought up to what the gateway
	// serves as Desktop starts, and when its menu named a model magpie
	// serves no more (fishstar on Discord)
	gateway.DesktopListCheck = agent.SyncCatalogSoon
	// and, while Desktop's profile lists its models, each one's row in
	// /v1/models by the name Desktop looks it up by (lixiaoshuang15 on X)
	gateway.DesktopListApplied = agent.DesktopListApplied
	// a bare name an agent asks for goes to its own subscription, unless
	// magpie set the agent to the group magpie found by that name
	gateway.SetToGroup = agent.SetToGroup
	// and its auto mode classifier, on a sonnet tier that follows a main
	// model /model has moved, to the model it moved to
	gateway.ClassifierStandIn = agent.ClassifierStandIn
	// the tiers themselves follow once settings.json has settled, with
	// magpie's window closed too (JackyFill on X)
	gateway.ClaudeCalled = agent.ClaudeCalled
	// and its Explore and Plan subagents, which inherit the lead's model
	// past CLAUDE_CODE_SUBAGENT_MODEL, to the model set for its subagents
	gateway.ClaudeSubagent = agent.ClaudeSubagent
	// a Codex that reaches magpie for account failover alone is handed
	// only its own models (#1385)
	gateway.CodexOwnOnly = agent.CodexOwnOnly
	// what magpie doctor asks this one of the agents set to it
	gateway.DoctorAgents, gateway.DoctorAgentModels = agent.Doctor, agent.DoctorModels
	// a Claude Code or Claude Desktop whose user turned its tool search
	// off is given the router's tools on demand (#7349)
	gateway.HubSearchOff = agent.HubSearchOff
	// and an OpenCode 2, whose code mode searches its MCP tools, every
	// tool whole (#6200)
	gateway.HubFindsFrom = agent.HubFindsFrom
	// what magpie writes into an agent's TOML, YAML or dotenv config says
	// so in a comment, for whoever reads it once magpie is gone
	agent.MarkWritten()
	// the Codex app's titles, descriptions and summaries, which it asks
	// for on a model of its own, on the model of magpie's picked beside
	// its ChatGPT sign-in rather than on that account (atom_Ray on X)
	gateway.CodexSideModel = agent.CodexSideModel
	gateway.CodexModelNow = agent.CodexModelNow
	gateway.CodexSideSet = agent.CodexSideSet
	// the list the Codex app reads from a file beside the ChatGPT sign-in,
	// its picker showing magpie's models only so (laddieyao on Discord),
	// written again when the backend's list changes
	agent.CodexDesktopList = gateway.CodexDesktopCatalog
	gateway.CodexDesktopChanged = agent.SyncCatalogSoon
	// the setup kept the same on every computer, by whichever serves
	gateway.WhileServing = append(gateway.WhileServing, davsync.Run)
	// and the setup backed up into a folder here by itself (jwaitq)
	gateway.WhileServing = append(gateway.WhileServing, backup.RunAuto)
	// and dsh's patch lists, which dsh reads live: a route left behind by
	// something else writing the file fails every session there until
	// magpie writes its own list again
	gateway.WhileServing = append(gateway.WhileServing, agent.KeepDshWired)
	// and an account stopped for a while used again once its time is up,
	// the agents on its models wired through magpie again
	gateway.WhileServing = append(gateway.WhileServing, func(ctx context.Context) {
		provider.KeepTimedOffWoken(ctx, agent.SyncCatalogSoon)
	})
	// and Claude Magpie.app made again when an older magpie made it: it
	// ran Desktop from the user's Claude.app, which then wouldn't open
	// beside it (baranwang on X)
	gateway.WhileServing = append(gateway.WhileServing, agent.KeepClaudeMagpieCurrent)
	// and every agent's own telemetry off while Settings › Privacy & Security says so,
	// an agent found since too
	gateway.WhileServing = append(gateway.WhileServing, agent.KeepTelemetryAllOff)
	// and the Claude Code magpie downloaded for a machine with none (a
	// server's, a container's), at Claude Code's newest release: its runs
	// turn its own updater off
	gateway.WhileServing = append(gateway.WhileServing, claudecode.KeepCurrent)
	// and the library's skills from GitHub and git repositories, fetched
	// again by themselves when that is switched on (0xYaCo on X)
	gateway.WhileServing = append(gateway.WhileServing, library.KeepSkillsCurrent)
	// and the request archive, when it is on, goes to the bucket sync is to
	gateway.ArchiveBucket = func() (gateway.Putter, bool) {
		if b, ok := davsync.SyncBucket(); ok {
			return b, true
		}
		return nil, false
	}
	// and kept there under its size, a bucket grown before that brought
	// under it once the gateway starts
	gateway.WhileServing = append(gateway.WhileServing, gateway.KeepBucketArchiveBounded)
	if len(args) == 0 {
		if hasGUI {
			return runOpened()
		}
		// no desktop here (a server, a container): the gateway, as the
		// daemon runs it
		gateway.Serves = "daemon"
		return serve()
	}
	// a magpie:// link the system handed over (Windows, Linux): the app
	// opens it for the user to confirm
	if strings.HasPrefix(strings.ToLower(args[0]), "magpie:") {
		if !hasGUI {
			return errors.New("magpie: open " + args[0] + " on a computer with the app, or run `magpie web` and add the provider there")
		}
		return runGUI(false, args[0])
	}
	// how this process was started, for the Routing page of another magpie on
	// this computer to name the one that serves the gateway (#2606)
	switch args[0] {
	case "web":
		gateway.Serves = "web"
	case "daemon", "serve":
		gateway.Serves = "daemon"
	case "tray", "app", "gui", "panel", "-Embedding":
		gateway.Serves = "app"
	}
	switch args[0] {
	case "daemon":
		// bare, or flags only (--web, --web=, the TLS pair): the gateway in
		// the foreground, what the service runs (`daemon --web=<地址>` is
		// what `daemon install --web` and `daemon web on` write into the
		// service's arguments); else the service's commands
		if len(args) > 1 && !strings.HasPrefix(args[1], "-") {
			return daemonCmd(args[1:])
		}
		return daemonRun(args[1:])
	case "serve":
		// hidden alias: a service installed by a magpie of before still
		// runs `serve` in its ExecStart, until it is installed again
		if len(args) > 1 {
			if cmd, _, err := parseDaemon(args[1:]); err == nil && cmd != "status" {
				return daemonCmd(args[1:])
			}
			return daemonRun(args[1:])
		}
		return daemonRun(nil)
	case "web":
		return webCmd(args[1:])
	case "stop":
		// the service the daemon runs: nothing else (the app's gateway is
		// quit from the app itself)
		return stopCmd()
	case "tray":
		return runGUI(false, "")
	case "app", "gui":
		// `magpie gui settings`: the window on that tab, as a restart to
		// update from it comes back (update.RelaunchArgs)
		if len(args) > 1 {
			return runWindow(args[1])
		}
		return runGUI(true, "")
	case "-Embedding":
		// Windows starting magpie for a click on one of its notifications
		// (a usage alert, #368) left in the Action Center after it quit:
		// the window, on the Usage page
		return runWindow("usage")
	case "panel":
		return runPanel()
	case "uninstall":
		if hasGUI && slices.Equal(args, []string{"uninstall", "--window"}) {
			gateway.Serves = "app"
			return runUninstallWindow()
		}
		return uninstallCmd(args[1:])
	}
	return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
}

// daemonRun is the daemon's own run: the gateway in the foreground, with
// the page when --web says so — what the service runs, and what `magpie
// serve` was.
func daemonRun(args []string) error {
	args, err := tlsFlags(args)
	if err != nil {
		return err
	}
	web := ""
	for _, a := range args {
		switch {
		case a == "--web":
			web = webAddr
		case strings.HasPrefix(a, "--web="):
			web = strings.TrimPrefix(a, "--web=")
			if _, _, err := net.SplitHostPort(web); err != nil {
				return fmt.Errorf("magpie daemon: --web=%s isn't host:port", web)
			}
		default:
			return fmt.Errorf("magpie daemon: unknown %q · magpie daemon [--web[=host:port]] [--tls-cert <file> --tls-key <file>]", a)
		}
	}
	proc.UserPath() // as magpie web's (#3803)
	proc.KeepReaping(context.Background())
	softMemoryLimit() // as magpie web's
	if web == "" {
		return serve()
	}
	// the models a Remote magpie's agents are on, as the app follows them
	go agent.KeepFollowingRemote(context.Background(), 30*time.Second)
	// and a Remote magpie's skills and prompts (frankittee)
	go library.KeepBorrowing(context.Background(), 30*time.Second)
	w, err := gui.StartWeb(web, version)
	if err != nil {
		return err
	}
	// a SIGTERM drains, as serve's (serve_drain.go)
	defer stopGatewayOnSignalAs(func(sig os.Signal) {
		drainOnSignal(gui.ServedGateway(), sig)
		w.Close()
	})()
	public := advertisedURL()
	fmt.Println(green.Render("●"), "magpie gateway on", bold.Render(gateway.URL()))
	fmt.Println(muted.Render("  OpenAI  "), public+"/v1/chat/completions", muted.Render("·"), public+"/v1/responses")
	fmt.Println(muted.Render("  Anthropic"), public+"/v1/messages")
	if l := tlsLine(); l != "" {
		fmt.Println(l)
	}
	if !w.ServesGateway() {
		fmt.Println(amber.Render("!"), "another magpie serves the gateway there: this one serves it once that one stops")
	}
	printWeb(w)
	return w.Wait()
}

// stopCmd: magpie stop — the service magpie daemon runs, stopped.
func stopCmd() error {
	st, err := daemon.Get()
	if err != nil {
		return err
	}
	if !st.Installed {
		fmt.Println("the magpie service isn't installed ·", muted.Render("magpie daemon install"))
		return nil
	}
	if err := daemon.Stop(); err != nil {
		return err
	}
	fmt.Println(green.Render("✓"), "the magpie service is stopped")
	return nil
}
