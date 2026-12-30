package sessions

import (
	"github.com/yetone/magpie/internal/catalog"
	"reflect"
	"slices"
	"time"
)

// keptStats are the ranges statsReadAll last read, and what they were read
// from. The Usage page asks for its range every 10 s and the Sessions page
// for 7, 30 and every day every 15 s; between two polls the files mostly
// haven't changed, and each read put every session of every range together
// again: ~1.1 GB a minute and a third, a fifth of all magpie allocated
// (#2278). Guarded by mu.
var keptStats statsHeld

type statsHeld struct {
	files []keptFile
	from  *statsFrom
	today time.Time
	gen   uint64
	// names are the aliases the ranges' models are counted under
	// (provider.UsageNamesKey)
	names  string
	ranges map[int]keptRange
	// native is every listed session's agent|id, nil when no read asked
	// for it; shared, so read only
	native map[string]bool
	// the answers the reads got from the prices, Codex's names and Claude
	// Desktop's, asked again before the ranges are given out
	prices  map[string]*catalog.Price
	titles  titleAnswers
	desktop map[string]string
	// orca is the generation of Orca's names the ranges were read with
	// (orcaNamesGen): a chat renamed in Orca changes none of its files
	orca uint64
}

// keptRange is one range's Stats, and when a read last asked for it.
type keptRange struct {
	Stats
	asked time.Time
}

// rangeKeptFor is how long a range no read asks for is brought up to date
// with those that are: the pages ask for theirs every 10 and 15 s.
const rangeKeptFor = time.Minute

// titleAnswers are the answers a titles func gave, to be asked again
// (answersStill). Nearly every id has no title, and a map of every session's
// id held 3MB for a history of 18k files (#2278): an id answered "" is
// only listed, sorted and without repeats once settled.
type titleAnswers struct {
	named   map[string]string
	none    []string
	settled int // how much of none is
}

func (a *titleAnswers) note(id, t string) {
	if t == "" {
		a.none = append(a.none, id)
		return
	}
	if a.named == nil {
		a.named = map[string]string{}
	}
	a.named[id] = t
}

// settle sorts none and drops its repeats, and its slack.
func (a *titleAnswers) settle() {
	// most of what a read brought up to date (statsHeld.grow) adds is there
	n := a.settled
	for _, id := range a.none[a.settled:] {
		if _, ok := slices.BinarySearch(a.none[:a.settled], id); !ok {
			a.none[n], n = id, n+1
		}
	}
	if n > a.settled {
		slices.Sort(a.none[:n])
		a.none = slices.Clip(slices.Compact(a.none[:n]))
	}
	a.none = a.none[:min(n, len(a.none))]
	a.settled = len(a.none)
}

// still reports whether titles answers each id as it did.
func (a *titleAnswers) still(titles func(string) string) bool {
	for id, t := range a.named {
		if titles(id) != t {
			return false
		}
	}
	for i, id := range a.none {
		if (i == 0 || id != a.none[i-1]) && titles(id) != "" {
			return false
		}
	}
	return true
}

// keptFile is what of a listed file a range's stats are made from: its
// parse (a published parse is never written, a changed file gets a new
// one), and what the listing says of it.
type keptFile struct {
	path, key, agent, wsl string
	size                  int64
	mod                   int64
	main, readOnly        bool
	st                    *state
}

func keptFileOf(f file) keptFile {
	return keptFile{path: f.path, key: f.key, agent: f.agent, wsl: f.m().wsl, size: f.size, mod: f.mod.UnixNano(),
		main: f.main, readOnly: f.readOnly, st: cache[f.path]}
}

// answersStill reports whether prices, names and desktop are still what
// price, titles and Claude Desktop's names answer.
func answersStill(prices map[string]*catalog.Price, names *titleAnswers, desktop map[string]string,
	price func(string) *catalog.Price, titles func(string) string) bool {
	for model, p := range prices {
		if !reflect.DeepEqual(price(model), p) {
			return false
		}
	}
	if !names.still(titles) {
		return false
	}
	if len(desktop) > 0 {
		ids := make([]string, 0, len(desktop))
		for id := range desktop {
			ids = append(ids, id)
		}
		return reflect.DeepEqual(DesktopTitles(ids), desktopKnown(desktop))
	}
	return true
}

// keptRanges is how many ranges are kept: the page asks for three, and a
// days= of any other number is not kept beside them for ever.
const keptRanges = 8

// desktopKnown is names without the ids that have none, as DesktopTitles
// gives them.
func desktopKnown(names map[string]string) map[string]string {
	out := map[string]string{}
	for id, n := range names {
		if n != "" {
			out[id] = n
		}
	}
	return out
}

func forgetKeptStats() {
	keptStats.files, keptStats.from, keptStats.ranges, keptStats.native = nil, nil, nil, nil
	keptStats.prices, keptStats.titles, keptStats.desktop = nil, titleAnswers{}, nil
}
