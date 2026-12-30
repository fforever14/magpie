package cli

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"time"

	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/daemon"
	"github.com/yetone/magpie/internal/gui"
	"github.com/yetone/magpie/internal/library"
	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"

	"github.com/yetone/magpie/internal/gateway"
)

// containerNote follows the addresses magpie finds for itself in a
// container, which are the container's own: other machines reach it at
// the host's, and other containers on the host at the bridge's gateway
// (jiezhengj on Discord: 172.17.0.1 on a NAS), containerLine's.
const containerNote = "these are the container's own addresses: other machines use the host's, and MAGPIE_PUBLIC_URL=http://<host>:<port> puts it here"

// containerLine is where other containers on this host reach the gateway
// while magpie runs in one, "" when that isn't known. In a LazyCat app on
// the box's bridge network it says how the box's LAN address gets the
// port, which LazyCat publishes only to its client's devices (mtoolstec
// on X).
func containerLine() string {
	if gateway.LazyCatURL() != "" && !gateway.LazyCatBox() {
		port := gateway.Port()
		return muted.Render("  only devices with the LazyCat client reach " + gateway.LazyCatURL() + "; for the box's LAN IP on port " + port + ", forward port " + port + " to Magpie in LazyCat's LAN port forwarding app")
	}
	if u := gateway.ContainerHostURL(); u != "" {
		return muted.Render("  other containers on this host ") + u
	}
	return ""
}

// shareLines are where other machines reach the gateway while it is shared
// from Settings, for the banner.
func shareLines() []string {
	if s := settings.Load(); !s.LAN || s.LANKey == "" {
		return nil
	}
	var out []string
	for _, u := range gateway.LANURLs() {
		out = append(out, muted.Render("  network ")+" "+u)
	}
	if gateway.ContainerAddrs() {
		out = append(out, muted.Render("  "+containerNote))
	}
	if l := containerLine(); l != "" {
		out = append(out, l)
	}
	return out
}

// advertisedURL is what the CLIs print for other machines: the public
// address when MAGPIE_PUBLIC_URL is valid, otherwise the one reached from
// this machine.
func advertisedURL() string {
	if u := gateway.PublicURL(); u != "" {
		return u
	}
	return gateway.URL()
}

// keyNote is said beside the gateway's own key, of when it is taken.
func keyNote() string {
	// pinned to one network address, the gateway hears this machine from
	// that address too, never from loopback, so the token printed beside
	// this is refused here as well (#8879)
	if u, err := url.Parse(gateway.URL()); err == nil && gateway.OnNetwork() && !net.ParseIP(u.Hostname()).IsLoopback() {
		return "(not taken here: it listens on " + u.Hostname() + " alone, so this machine needs an enabled gateway key too — Settings › Gateway keys)"
	}
	if gateway.KeyHere() {
		return "(asked of this computer's apps too: Advanced › Require a key on this computer; from other machines, an enabled gateway key)"
	}
	if settings.Shared().LAN || gateway.OnNetwork() {
		if gateway.InContainer() {
			return "(anything works inside the container; from its host and other machines, an enabled gateway key)"
		}
		return "(anything works from this machine; from others, an enabled gateway key)"
	}
	return "(anything works; the gateway only listens on localhost)"
}

// printServe prints where the gateway's is, its key, and what keeps it
// from serving well: an unreadable providers file, no models, signed-out
// agents, magpie's folder on a network filesystem.
func printServe() {
	public := advertisedURL()
	fmt.Println(green.Render("●"), "magpie gateway on", bold.Render(gateway.URL()))
	fmt.Println(muted.Render("  OpenAI  "), public+"/v1/chat/completions", muted.Render("·"), public+"/v1/responses")
	fmt.Println(muted.Render("  Anthropic"), public+"/v1/messages")
	fmt.Println(muted.Render("  key     "), gateway.OwnKey(), muted.Render(keyNote()))
	if l := tlsLine(); l != "" {
		fmt.Println(l)
	}
	for _, l := range shareLines() {
		fmt.Println(l)
	}
	n := len(provider.Catalog())
	if err := provider.FileError(); err != nil {
		fmt.Println(amber.Render("!"), err) // served without it, as no providers
	}
	if l := netfsLine(); l != "" {
		fmt.Println(l)
	}
	if n == 0 {
		fmt.Println(amber.Render("!"), "no models yet · add one on the web page's Providers tab")
	}
	for _, x := range provider.Excluded() {
		if x.SignedOut {
			fmt.Println(amber.Render("!"), x.Agent+":", x.Why)
		}
	}
}

// serve: the gateway alone, in the foreground — what `magpie daemon`
// runs, as the service does (`magpie daemon install`), and what `magpie
// serve` ran.
func serve() error {
	s := gateway.New()
	catalog.Seed()         // the shipped copy, when models.dev can't be reached
	go catalog.KeepFresh() // new models' prices, in a gateway left running
	// ListenAndServe fetches missing account lists while serving, including
	// accounts signed in by another process after startup (#7945)
	// Codex's background app-server, restarted when it has the list from
	// before a change and no codex session is on it
	go agent.KeepCodexDaemonCurrent(context.Background())
	go agent.KeepCodexRolloutsPortable(context.Background())
	// the Antigravity app's WSL mode follows its row (Windows only)
	go agent.KeepAntigravityWSLFollowed(context.Background())
	// a launch agent an older magpie wrote, brought up to date (#2961)
	daemon.Mend()
	printServe()
	// an update put in where this runs from is restarted into
	// (serve_follow.go)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	follow := newServeFollow(s, stop)
	if follow != nil {
		gateway.SetRestarter(follow.answer)
		gateway.SetForceRestarter(follow.answerNow)
		go follow.run(ctx)
	}
	// another magpie using this one updated (serve_update.go), and this
	// one's own Remote magpies follow it
	gateway.SetUpdater(serveUpdateAsked(follow))
	gateway.SetPusher(servePusher{follow}) // an update pushed to it
	go provider.KeepRemotesUpdated(ctx, version)
	// the models a Remote magpie's agents are on, as the app follows them
	go agent.KeepFollowingRemote(ctx, 30*time.Second)
	// and the skills and prompts of a Remote magpie whose Library is
	// used here, as the app's KeepLinked reads them (frankittee)
	go library.KeepBorrowing(ctx, 30*time.Second)
	// memory kept as the app's backend keeps it: conversations read and
	// the nightly tidy through this gateway, retention, and memories read
	// for search by meaning; Docker's default runs this (#7399)
	serveMemory = gui.KeepMemory(ctx, s)
	drained := make(chan struct{})
	// a SIGTERM (Kubernetes', Docker's, a service manager's) finishes the
	// requests in flight first (serve_drain.go)
	finish := stopGatewayOnSignalAs(func(sig os.Signal) {
		drainOnSignal(s, sig)
		stop()
		<-drained
	})
	err := s.ListenAndServe(ctx)
	close(drained)
	finish()
	if exe := follow.restartTo(); exe != "" {
		// the plugin hosts end, waited for, first, as magpie web's
		// reexec does (#3285)
		log.Printf("magpie daemon: restarting into %s", exe)
		return serveRestart(exe, os.Args[1:], os.Environ(), plugin.EndHosts)
	}
	return err
}

// serveMemory is closed once the memory workers serve started have put
// what they read away (gui.KeepMemory), for the tests. nil while serve
// never ran.
var serveMemory <-chan struct{}
