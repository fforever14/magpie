package egress

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/update"
)

// The slim-down's outbound whitelist (SLIMMING #5, 修订 E): magpie's own
// requests go to model calls, account sign-in and refresh, the model
// catalog and the plugin market, sync and backup endpoints, and the icons
// proxy — nothing else. No telemetry, no statistics, no official update
// feed. This test holds one thing:
//
//   - a survey of the repo's Go sources: every URL literal in code (with
//     comments and doc prose stripped) on a host the whitelist speaks of
//     is on the allowlist, or is one of the declared non-request uses
//     (a const shown to the user, a CORS origin, an OAuth client_uri, a
//     market server's metadata — data, not a request magpie makes).
//
// The runtime half is TestEgressProbeAllowedAndUpdatesRefused below: the
// probe through the production client, the official update hosts refused
// by update's own transport. There is no runtime gate for other hosts —
// the survey above is their enforcement — and nothing here stands in for
// one.
//
// Not covered here, by nature: addresses a provider's preset or the user
// typed in, and the site/ folder, which is the website's own deploy.

// outboundAllowed are the URL literals that are magpie's own requests.
var outboundAllowed = []string{
	// the icons proxy, and the site's pictures (bark and chat push)
	"https://usemagpie.ai/api/icon",
	"https://usemagpie.ai/apple-touch-icon.png",
	// the plugin market's catalog and readmes, and their GitHub fallback
	"https://usemagpie.ai/api/plugins/",
	"https://raw.githubusercontent.com/magpie-community/plugins/",
	// the update feed's address is named only as a default the private
	// build never asks (updates are blocked at the transport layer,
	// update.OfficialOff)
	"https://usemagpie.ai/api/latest",
	// docs links in messages shown to the user (netfs's warning about
	// network filesystems): text, never a request
	"https://usemagpie.ai/docs/",
}

// outboundDeclared are URL literals that are values, not requests magpie
// sends: where each is used is named, so a reviewer can check the use
// hasn't become a request. A new entry needs its use said here.
var outboundDeclared = []string{
	// artifact/share.go's defaultShareURL: a share the user asks for
	// goes to the site they chose; this is the default's spelling
	"https://usemagpie.ai",
	// gateway/omarchy.go's siteOrigins: which origins the gateway's
	// omarchy page answers, a CORS allowlist — nothing is requested
	"https://www.usemagpie.ai",
	// library/artifacts.go and market.go: an entry's picture and site,
	// shown on the page; sent to no one
	"https://usemagpie.ai/favicon.png",
	// market.go's doc map and sentry's remote server: market entries the
	// user installs; the request is the user's server call, not ours
	"https://mcp.sentry.dev/mcp",
	"https://docs.sentry.io/product/sentry-mcp/",
	// internal/egress's own probe: the subscription risk-control trace on
	// the host Claude requests go to (TraceURL above), which the page
	// shows the result of; user-initiated sharing and this probe are the
	// two exceptions 修订 E keeps, and both are said here
	"https://api.anthropic.com/cdn-cgi/trace",
}

// allowedMatches says whether a URL literal is whitelisted as a request
// or declared as a value.
func allowedMatches(u string) bool {
	for _, a := range outboundAllowed {
		if strings.HasPrefix(u, a) {
			return true
		}
	}
	for _, a := range outboundDeclared {
		// an exact value, or a deeper path only when the declaration
		// itself is a path: the bare site's root is never a prefix that
		// lets its other paths through
		if u == a {
			return true
		}
		if strings.HasSuffix(a, "/") && strings.HasPrefix(u, a) {
			return true
		}
	}
	return false
}

var urlRe = regexp.MustCompile(`https?://[A-Za-z0-9._~:/?#\[\]@!$&'()*+,;=%-]+`)

// watchedHost says whether the URL is on a host this test holds to the
// whitelist: magpie's site, its telemetry-and-stats hosts (any literal
// naming one fails here), the plugin fallback, and the declared probe.
func watchedHost(u string) bool {
	for _, h := range []string{
		"usemagpie.ai", "posthog", "mixpanel", "amplitude", "sentry", "segment.io",
		"raw.githubusercontent.com/magpie-community", "api.anthropic.com/cdn-cgi",
	} {
		if strings.Contains(u, h) {
			return true
		}
	}
	return false
}

// blockComment strips /* */ blocks; lineComment strips // comments that
// are not inside a string literal (a crude scan is fine: a "//" inside a
// URL literal would have been cut by the scheme check anyway).
func stripComments(src string) string {
	var out strings.Builder
	inBlock, inStr, inRune, inRaw := false, false, false, false
	for i := 0; i < len(src); i++ {
		c := src[i]
		next := byte(0)
		if i+1 < len(src) {
			next = src[i+1]
		}
		switch {
		case inBlock:
			if c == '*' && next == '/' {
				inBlock = false
				i++
			}
		case inStr:
			out.WriteByte(c)
			if c == '\\' && next != 0 {
				out.WriteByte(next)
				i++
			} else if c == '"' {
				inStr = false
			}
		case inRune:
			out.WriteByte(c)
			if c == '\\' && next != 0 {
				out.WriteByte(next)
				i++
			} else if c == '\'' {
				inRune = false
			}
		case inRaw:
			out.WriteByte(c)
			if c == '`' {
				inRaw = false
			}
		case c == '/' && next == '*':
			inBlock = true
			i++
		case c == '/' && next == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			if i < len(src) {
				out.WriteByte('\n')
			}
		case c == '"':
			inStr = true
			out.WriteByte(c)
		case c == '\'':
			inRune = true
			out.WriteByte(c)
		case c == '`':
			inRaw = true
			out.WriteByte(c)
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}

func TestOutboundURLsAreWhitelisted(t *testing.T) {
	root := "../.."
	var found []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "site" || name == "node_modules" || name == "testdata" || name == "docs" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if strings.Contains(path, filepath.Join("internal", "egress")) && strings.HasSuffix(path, "outbound_whitelist_test.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for i, line := range strings.Split(stripComments(string(b)), "\n") {
			for _, u := range urlRe.FindAllString(line, -1) {
				u = strings.TrimRight(u, ".,;)")
				if !watchedHost(u) {
					continue
				}
				if allowedMatches(u) {
					continue
				}
				found = append(found, path+":"+itoa(i+1)+" "+u)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Errorf("URL literals off the outbound whitelist (SLIMMING #5):\n%s",
			strings.Join(found, "\n"))
	}
}

// TestEgressProbeAllowedAndUpdatesRefused checks the two runtime paths a
// request can take, both in their production form — no gate of the test's
// own. Allowed: the declared probe (TraceURL, pointed here at a local
// fake) goes out through lookup and the production Client, whatever
// netproxy has installed. Refused: the official update hosts are turned
// back by update's own transport before a connection (update.OfficialOff),
// reached here through its public entry. Everything not named on the
// whitelist or declared below has no runtime gate at all: for those the
// enforcement is the source scan above, and this test says so rather than
// stand in a refusal production doesn't make.
func TestEgressProbeAllowedAndUpdatesRefused(t *testing.T) {
	// the feed is the build's own: MAGPIE_UPDATE_FEED in the environment
	// would send update.Latest at a host of whoever ran the test
	t.Setenv("MAGPIE_UPDATE_FEED", "")
	var served atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served.Add(1)
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintln(w, "ip=127.0.0.1")
		fmt.Fprintln(w, "loc=US")
	}))
	defer fake.Close()

	// allowed: the declared probe, on the fake, through the production
	// lookup and client (http.DefaultClient, netproxy included)
	oldTrace := TraceURL
	TraceURL = fake.URL + "/cdn-cgi/trace"
	t.Cleanup(func() { TraceURL = oldTrace })
	res := lookup(context.Background(), "direct", time.Second)
	if res.Error != "" {
		t.Fatalf("the declared probe should pass: %s", res.Error)
	}
	if served.Load() != 1 {
		t.Fatalf("the fake was asked %d times, want exactly the probe", served.Load())
	}

	// refused: the official update hosts, through the production entry —
	// nothing connects, and the fake sees nothing of it
	if _, err := update.Latest(context.Background()); !errors.Is(err, update.ErrOfficialOff) {
		t.Fatalf("the official update feed should be refused by update's transport: %v", err)
	}
	if served.Load() != 1 {
		t.Fatalf("the fake was asked %d times past the probe", served.Load())
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
