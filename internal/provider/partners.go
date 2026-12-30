package provider

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/lazyre"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Partners were services that paid to be listed first in the add sheet.
// The slim build fetches nothing from usemagpie.ai's partner list and the
// add sheet lists none: what is kept here is the record of every partner
// ever listed (partners.json's Seen), so a provider added from one still
// finds its preset — its endpoints, regions and key page (Preset,
// PresetSearches, keyRegion), and its logo stays (keptPartnerIcons).

// KindPartner is a partner's Kind, as a saved provider of one carries it.
const KindPartner Kind = "partner"

// MaxPartners is the most partners of each kind validPartners kept of a
// list; it bounds what an old cache file is read back as, too.
const MaxPartners = 12

// Partner is one entry of the list, as a cache file holds it: a preset,
// its tagline in each language, the languages it was shown in, and when
// it was shown.
type Partner struct {
	PresetDef
	// IconURL is the partner's logo, kept beside the user's own pictures
	// and shown as Icon.
	IconURL string `json:"iconUrl,omitempty"`
	// Notes is the tagline by language ("en", "zh", "zh-TW", "ja", ...);
	// "en" stands in for a language without one.
	Notes map[string]string `json:"notes,omitempty"`
	// Langs, when set, are the only languages the partner is listed in.
	Langs []string `json:"langs,omitempty"`
	// From and Until bound when it is listed; zero is unbounded.
	From  time.Time `json:"from,omitzero"`
	Until time.Time `json:"until,omitzero"`
	// Plugin is the npm package of a partner listed on the Plugins page:
	// one with no endpoint, which the add sheet never lists.
	Plugin string `json:"plugin,omitempty"`
}

// IsPlugin reports whether the partner was listed on the Plugins page,
// not in the add sheet.
func (p Partner) IsPlugin() bool { return p.Plugin != "" }

// Live reports whether the partner was listed at now.
func (p Partner) Live(now time.Time) bool {
	return (p.From.IsZero() || !now.Before(p.From)) && (p.Until.IsZero() || now.Before(p.Until))
}

// partnerCache is what is kept on disk: every partner ever listed (Seen),
// so a provider added from one that has since left still finds its preset.
// The list itself (Partners) and the fetch bookkeeping (At, Tried, Error)
// are read as they were written and never refreshed.
type partnerCache struct {
	At       time.Time `json:"at"`
	Partners []Partner `json:"partners"`
	// Tried is when the last fetch started, and Error how it ended. No
	// fetch runs again; the fields are read as they were written.
	Tried time.Time          `json:"tried,omitzero"`
	Error string             `json:"error,omitempty"`
	Seen  map[string]Partner `json:"seen,omitempty"`
}

var (
	partnerMu    sync.Mutex
	partnerState *partnerCache // nil until read from disk
	partnerGen   atomic.Uint64 // bumped whenever partnerState changes
)

var partnerID = lazyre.New(`^[a-z0-9][a-z0-9-]{1,40}$`)

// npmPackage is an npm package's name, as the plugin store checks one
// (internal/plugin's pkgName).
var npmPackage = lazyre.New(`^(@[a-z0-9][a-z0-9._~-]*/)?[a-z0-9][a-z0-9._~-]*$`)

func partnerCacheFile() string { return filepath.Join(appdir.Cache(), "partners.json") }

// loadPartners reads the list kept on disk the first time it's asked for;
// partnerMu held.
func loadPartners() {
	if partnerState != nil {
		return
	}
	partnerState = &partnerCache{Seen: map[string]Partner{}}
	b, err := os.ReadFile(partnerCacheFile())
	if err != nil {
		return
	}
	var c partnerCache
	if json.Unmarshal(b, &c) != nil {
		return
	}
	if c.Seen == nil {
		c.Seen = map[string]Partner{}
	}
	// what was written is checked again: the rules may be stricter now
	c.Partners = validPartners(c.Partners)
	for id, p := range c.Seen {
		if v := validPartners([]Partner{p}); len(v) == 1 && v[0].ID == id {
			c.Seen[id] = v[0]
		} else {
			delete(c.Seen, id)
		}
	}
	partnerState = &c
	partnerGen.Add(1)
}

// validPartners keeps the entries magpie could list safely, at most
// MaxPartners of the add sheet's and as many of the Plugins page's: an id
// of its own that no built-in preset has, a name, and https addresses
// only. What a partner may not set (a decision API, no key, an endpoint
// of the user's own) is cleared.
func validPartners(in []Partner) []Partner {
	var out []Partner
	ids := map[string]bool{}
	n := map[bool]int{}
	for _, p := range in {
		if err := checkPartner(p); err != nil || ids[p.ID] || n[p.IsPlugin()] == MaxPartners {
			continue
		}
		ids[p.ID] = true
		n[p.IsPlugin()]++
		if p.IsPlugin() {
			// a plugin's partner is its name, its tagline, its logo and
			// its site: nothing a preset of it would carry
			out = append(out, Partner{
				PresetDef: PresetDef{ID: p.ID, Name: p.Name, Short: p.Short, Icon: p.Icon, Website: p.Website, SiteHost: p.SiteHost, Kind: KindPartner, Note: p.Notes["en"]},
				IconURL:   p.IconURL, Notes: p.Notes, Langs: p.Langs, From: p.From, Until: p.Until, Plugin: p.Plugin,
			})
			if !strings.HasPrefix(p.Icon, "file:") || IconFile(strings.TrimPrefix(p.Icon, "file:")) == "" {
				out[len(out)-1].Icon = "generic"
			}
			continue
		}
		p.Kind, p.Sponsored = KindPartner, false
		p.Decide, p.NoKey, p.Hosts = "", false, false
		p.Endpoint, p.EndpointHint, p.EndpointNeeded = "", "", ""
		for i := range p.Regions {
			p.Regions[i].Decide = ""
		}
		p.SplitAccounts = slices.ContainsFunc(p.Regions, func(r Region) bool { return placeOf(r) == "china" }) &&
			slices.ContainsFunc(p.Regions, func(r Region) bool { return placeOf(r) == "global" })
		if p.Chat == "" && p.Responses == "" && p.Anthropic == "" {
			// the first region is the default, as a built-in preset's is,
			// unless it is China's or Global's and the user is in the
			// other (homeRegion): its key page, site and catalog with it
			r := p.Regions[homeRegion(p.Regions, inMainlandChina())]
			p.Chat, p.Responses, p.Anthropic = r.Chat, r.Responses, r.Anthropic
			p.KeysURL, p.Website, p.Catalog = cmp.Or(r.KeysURL, p.KeysURL), cmp.Or(r.Website, p.Website), cmp.Or(r.Catalog, p.Catalog)
			if r.Website != "" {
				p.SiteHost = r.SiteHost
			}
		}
		p.Note = p.Notes["en"]
		if !strings.HasPrefix(p.Icon, "file:") || IconFile(strings.TrimPrefix(p.Icon, "file:")) == "" {
			p.Icon = "generic"
		}
		out = append(out, p)
	}
	return out
}

// homeRegion is the region a new provider of a partner started at: the
// first, unless the first is China's or Global's and the other is listed
// too, when it is the one where the user is (inChina, from this
// computer's time zone). Only a region named for China or Global counts.
func homeRegion(rs []Region, inChina int) int {
	if len(rs) < 2 || inChina == 0 {
		return 0
	}
	first := placeOf(rs[0])
	if first == "" {
		return 0
	}
	want := "global"
	if inChina > 0 {
		want = "china"
	}
	if first == want {
		return 0
	}
	if i := slices.IndexFunc(rs, func(r Region) bool { return placeOf(r) == want }); i > 0 {
		return i
	}
	return 0
}

// placeOf says whether a region is China's ("china"), Global's ("global")
// or neither (""), by its id or its name.
func placeOf(r Region) string {
	id, name := strings.ToLower(r.ID), strings.ToLower(strings.TrimSpace(r.Name))
	switch {
	case id == "cn" || id == "china" || name == "china" || name == "china mainland" || name == "mainland china":
		return "china"
	case id == "global" || id == "intl" || name == "global" || name == "international":
		return "global"
	}
	return ""
}

// inMainlandChina says whether this computer's time zone is mainland
// China's: 1 it is, -1 it isn't, 0 unknown (no zone could be read). A
// var, so a test sets where it is.
var inMainlandChina = func() int { return chinaZone(cmp.Or(LocalZone(), systemZoneName())) }

// chinaZone reads a time zone's name: an IANA name, or Windows' own,
// whose China Standard Time is Beijing's (Hong Kong's too, which Windows
// doesn't tell apart). Hong Kong, Macau and Taipei have zones of their
// own, so they are abroad.
func chinaZone(name string) int {
	switch name {
	case "":
		return 0
	case "Asia/Shanghai", "Asia/Urumqi", "Asia/Chongqing", "Asia/Chungking", "Asia/Harbin", "Asia/Kashgar", "PRC", "China Standard Time":
		return 1
	}
	return -1
}

func checkPartner(p Partner) error {
	if !partnerID.MatchString(p.ID) {
		return errors.New("bad id")
	}
	if builtinPreset(p.ID) != nil {
		return errors.New("a built-in preset's id")
	}
	if strings.TrimSpace(p.Name) == "" {
		return errors.New("no name")
	}
	if p.IsPlugin() {
		// a package's name alone: the Plugins page installs it as npm
		// has it, and knows it installed by that name
		if len(p.Plugin) > 214 || !npmPackage.MatchString(p.Plugin) {
			return errors.New("not an npm package's name")
		}
		if p.Chat != "" || p.Responses != "" || p.Anthropic != "" || len(p.Regions) > 0 {
			return errors.New("a plugin's partner with an endpoint")
		}
		for _, u := range []string{p.Website, p.IconURL} {
			if u != "" && !httpsURL(u) {
				return fmt.Errorf("not https: %s", u)
			}
		}
		return nil
	}
	if p.Chat == "" && p.Responses == "" && p.Anthropic == "" && len(p.Regions) == 0 {
		return errors.New("no endpoint")
	}
	urls := []string{p.Chat, p.Responses, p.Anthropic, p.Website, p.KeysURL, p.IconURL}
	for _, r := range p.Regions {
		if r.Chat == "" && r.Responses == "" && r.Anthropic == "" {
			return errors.New("a region with no endpoint")
		}
		urls = append(urls, r.Chat, r.Responses, r.Anthropic, r.KeysURL, r.Website)
	}
	for _, u := range urls {
		if u != "" && !httpsURL(u) {
			return fmt.Errorf("not https: %s", u)
		}
	}
	return nil
}

func httpsURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

// keptPartnerIcons are the pictures the partners known here show, which
// pruneIcons leaves: a provider added from a partner shows its logo, and
// no save of providers.json takes it away.
func keptPartnerIcons() []string {
	partnerMu.Lock()
	defer partnerMu.Unlock()
	loadPartners()
	var out []string
	for _, p := range partnerState.Seen {
		if name, ok := strings.CutPrefix(p.Icon, iconPrefix); ok {
			out = append(out, name)
		}
	}
	return out
}

// partnerPreset is the preset of a partner known here, for a provider
// added from it: never Sponsored now that none is listed.
func partnerPreset(id string) *PresetDef {
	partnerMu.Lock()
	defer partnerMu.Unlock()
	loadPartners()
	p, ok := partnerState.Seen[id]
	if !ok || p.IsPlugin() {
		return nil
	}
	d := p.PresetDef
	d.Sponsored = false
	return &d
}

// PartnerGen changes whenever the set of known partner presets changes,
// so callers caching derived vendor tables can tell without reallocating
// on every read.
func PartnerGen() uint64 { return partnerGen.Load() }

// PartnerPresets lists the preset of every partner known to this process,
// excluding plugin-only partners.
func PartnerPresets() []PresetDef {
	partnerMu.Lock()
	defer partnerMu.Unlock()
	loadPartners()
	if partnerState == nil || len(partnerState.Seen) == 0 {
		return nil
	}
	out := make([]PresetDef, 0, len(partnerState.Seen))
	for _, p := range partnerState.Seen {
		if p.IsPlugin() {
			continue
		}
		out = append(out, p.PresetDef)
	}
	return out
}

// partnersHeldForTest has partnerPreset read a test's list
// (PartnersForTest) where a test otherwise keeps to none.
var partnersHeldForTest atomic.Bool

func PartnersForTest(ps []Partner) (restore func()) {
	partnerMu.Lock()
	defer partnerMu.Unlock()
	was := partnerState
	c := &partnerCache{At: time.Now(), Partners: ps, Seen: map[string]Partner{}}
	for _, p := range ps {
		p.Kind = KindPartner
		c.Seen[p.ID] = p
	}
	partnerState = c
	partnersHeldForTest.Store(true)
	partnerGen.Add(1)
	return func() {
		partnerMu.Lock()
		defer partnerMu.Unlock()
		partnerState = was
		partnersHeldForTest.Store(false)
		partnerGen.Add(1)
	}
}
