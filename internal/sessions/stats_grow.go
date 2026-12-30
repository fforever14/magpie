package sessions

import (
	"reflect"
)

// While an agent works, its session's file grows between two polls of the
// Usage or Sessions page and nothing else does. Each poll then put every
// day and every session of every kept range together again: ~140 ms and
// ~97 MB for a history of 18k files, to change one day's rows and one
// session's (#2278). The ranges kept are brought up to date instead, from
// the files that changed: the sessions those files are of are summed up
// again, and the days those files' own changed on, from every file with
// something on them; the rest is the kept ranges' own.

// statsFrom is what a range's stats are made from beside the files' own
// parses.
type statsFrom struct {
	statsView
	identities map[string]CodexIdentity
	taskTitles map[codexTaskTitle]string
	// for the read alone, nil once kept: the files, with the usage
	// antigravityUsage gives them, the same as kept, and the folder and
	// app of each session of theirs
	files        []file
	kept         []keptFile
	folder, apps map[string]string
}

// statsView is how a read counts the files' parses.
type statsView struct {
	copies map[string]string // the session a copy's files count in, by key
	copied map[string]*state // what a copy's or a branch's file counts, by path
}

// statsOnly is the part of a range statsOfRange makes: the days in dates,
// and the sessions in keys. from is the range's first day.
type statsOnly struct {
	dates, keys map[string]bool
	from        string
}

// filesChanged is how the files listed differ from those kept.
type filesChanged struct {
	was []keptFile // those changed or gone, as kept
	now []int      // those changed or new, in the listing
	// moved: files came or went, so those after them are not where they
	// were. When none did, was[i] was where now[i] is.
	moved bool
}

// resyncWithin is how far the listing is looked through for where it and
// the kept files meet again after files came or went.
const resyncWithin = 64

// changedFiles is how files differ from kept. ok is false when too much
// does for the difference to be worth following, or when files both have
// are in another order.
func changedFiles(kept []keptFile, files []file) (c filesChanged, ok bool) {
	most := 64 + len(files)/8
	gone := map[fileOf]bool{}
	var came []int
	i, j := 0, 0
	for i < len(kept) || j < len(files) {
		if len(c.was)+len(c.now) > most {
			return c, false
		}
		if i < len(kept) && j < len(files) && kept[i].path == files[j].path {
			if kept[i] != keptFileOf(files[j]) {
				c.was, c.now = append(c.was, kept[i]), append(c.now, j)
			}
			i, j = i+1, j+1
			continue
		}
		// some went, or some came, or both: on to the nearest file both have
		a, b, met := resync(kept[i:], files[j:])
		if !met {
			return c, false
		}
		c.moved = true
		for ; a > 0; a-- {
			c.was = append(c.was, kept[i])
			gone[fileOf{kept[i].key, kept[i].path}] = true
			i++
		}
		for ; b > 0; b-- {
			c.now, came = append(c.now, j), append(came, j)
			j++
		}
	}
	for _, j := range came {
		if gone[fileOf{files[j].key, files[j].path}] {
			return c, false // it moved
		}
	}
	return c, true
}

// resync is how many files went from the front of kept, and how many came
// to the front of files, before the first both have.
func resync(kept []keptFile, files []file) (gone, came int, ok bool) {
	for n := 1; n <= resyncWithin; n++ {
		for g := max(0, n-len(files)); g <= min(n, len(kept)); g++ {
			c := n - g
			if g == len(kept) && c == len(files) ||
				g < len(kept) && c < len(files) && kept[g].path == files[c].path {
				return g, c, true
			}
		}
	}
	return 0, 0, false
}

// fileOf names a file in a listing.
type fileOf struct{ key, path string }

// fileRows is where a file's days are counted in the days' rows.
type fileRows struct {
	agent, cwd string
	st         *state
}

// changedIDs are the ids a and b, by id, don't say the same of.
func changedIDs[K comparable, V comparable](a, b map[K]V, changed func(K)) {
	if reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer() {
		return
	}
	for id, v := range a {
		if w, ok := b[id]; !ok || w != v {
			changed(id)
		}
	}
	for id := range b {
		if _, ok := a[id]; !ok {
			changed(id)
		}
	}
}
