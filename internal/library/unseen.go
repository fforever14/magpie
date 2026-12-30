package library

import (
	"fmt"
	"github.com/yetone/magpie/internal/skillscan"
	"github.com/yetone/magpie/internal/termsafe"
	"path/filepath"
	"slices"
	"strings"
)

// What is installed from the internet is what the user was shown (#11227).
// An install asked for with Seen empty reads what it fetched, and one that
// warns of something the user wasn't shown is refused with nothing
// written, until it is asked for with those warnings seen. A folder on
// this computer is the user's own: it is installed as it is, and its
// warnings are said on its row.

// UnseenError is an install refused for the warnings of what it fetched
// that the user wasn't shown. Nothing was written.
type UnseenError struct {
	Held []HeldUpdate
}

// Seen is what the install is asked for with once they were shown.
func (e *UnseenError) Seen() string {
	var all []string
	for _, h := range e.Held {
		all = append(all, h.Seen)
	}
	return strings.Join(all, ",")
}

func (e *UnseenError) Error() string {
	var names []string
	n := 0
	for _, h := range e.Held {
		names = append(names, oneLine(h.Name))
		n += len(h.Report.Findings) + h.Report.More
	}
	at := ""
	if h := e.Held[0]; len(h.Report.Findings) > 0 {
		f := h.Report.Findings[0]
		if at = oneLine(f.File); f.Line > 0 {
			at += fmt.Sprintf(":%d", f.Line)
		}
	}
	if n == 1 {
		return fmt.Sprintf("%s isn't installed: the safety check has a warning of it that wasn't shown yet (%s)", names[0], at)
	}
	return fmt.Sprintf("nothing is installed: the safety check has %d warnings that weren't shown yet, of %s (first %s)", n, strings.Join(names, ", "), at)
}

// oneLine is a name its repository chose as one line fit for a terminal.
func oneLine(s string) string {
	return strings.Join(strings.Fields(termsafe.Text(s)), " ")
}

type unseen struct {
	seen map[string]bool
	held []HeldUpdate
}

func newUnseen(seen string) *unseen {
	u := &unseen{seen: map[string]bool{}}
	for _, s := range strings.Split(seen, ",") {
		if s = strings.TrimSpace(s); s != "" {
			u.seen[s] = true
		}
	}
	return u
}

func (u *unseen) take(name string, had, now *skillscan.Report) {
	if had == nil {
		had = &skillscan.Report{}
	}
	if h := freshUpdate(name, had, now); h != nil && !u.seen[h.Seen] {
		u.held = append(u.held, *h)
	}
}

func (u *unseen) err() error {
	if len(u.held) == 0 {
		return nil
	}
	return &UnseenError{Held: u.held}
}

func wasShown(root, path string) bool {
	probes.Lock()
	defer probes.Unlock()
	for _, e := range probes.m {
		if e.p.root == root && (e.shown || path != "" && e.read[path]) {
			return true
		}
	}
	return false
}

func skillsUnseen(p *Probe, paths []string, seen string) error {
	if !skillscan.On() || !p.src.remote() {
		return nil
	}
	l, err := loadLocked()
	if err != nil {
		return err
	}
	u := newUnseen(seen)
	for _, c := range p.Candidates {
		if !slices.Contains(paths, c.Path) || wasShown(p.root, c.Path) {
			continue
		}
		from := filepath.Join(p.root, filepath.FromSlash(c.Path))
		if l.hadSkill(p.src, c, from) == nil {
			u.take(c.Name, nil, scanWhole(from, ""))
		}
	}
	return u.err()
}
