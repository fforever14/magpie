package usage

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/yetone/magpie/internal/gitrepo"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/sessions"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

// What the other computers spent in each repository, for the Sessions tab's
// Projects chart to count beside this computer's own sessions (cheez_ai on
// X). It comes from their days kept here (shared.go), whose calls name the
// repository they were made in since magpie shares it; a call without one,
// of an older magpie or of no repository, is in none of it.

// RepoUse is what one of the other computers spent in one repository, for
// one agent with one model.
type RepoUse struct {
	Computer string `json:"computer"` // its id
	Repo     string `json:"repo"`     // gitrepo.Key
	Agent    string `json:"agent"`
	Model    string `json:"model"`
	sessions.Tokens
	Cost   float64 `json:"cost"`
	Priced bool    `json:"priced"` // every call of it had a known price
}

type repoUseKey struct{ date, computer, repo, agent, model string }

// repoDay is a kept day summed up by repository, a few rows of what can be
// thousands of calls.
type repoDay struct {
	size int64
	mod  time.Time
	by   string // what prices and names a call, and the zone of the dates
	use  map[repoUseKey]RepoUse
	bad  time.Time // when its file couldn't be read; tried again in a minute
}

// repoDays are the kept days summed up, by file. One pass at a time looks
// which are to be read and reads them, never with the lock held.
var repoDays struct {
	sync.Mutex
	of   map[string]*repoDay
	pass *repoPass // the one under way
}

type repoPass struct {
	looked chan struct{} // closed when what is to be read is known
	done   chan struct{} // closed when it has been
}

// repoDaysBy is what prices, names and clears a call now, and the zone of
// the dates; a var for a test to hold it.
var repoDaysBy = func() string {
	return fmt.Sprintf("%s|%s|%s|%s", sessions.Local(), usagePriceCacheKey(time.Now()), clientAgentsKey(), clearedKey())
}

func ComputerNames() map[string]string { return sharedNames() }

func ForgetOthersRepoUse() {
	repoDays.Lock()
	defer repoDays.Unlock()
	repoDays.of = nil
}

func OthersRepoUse(from, to string, wait time.Duration) (use []RepoUse, stamp string, ok bool) {
	var since time.Time
	if from != "" {
		since, _ = time.ParseInLocation(time.DateOnly, from, sessions.Local())
	}
	srcs, _ := syncedSources(since)
	if len(srcs) == 0 {
		return nil, "", true
	}
	ctx, stop := context.WithTimeout(context.Background(), wait)
	defer stop()
	for {
		pass := passRepoDays(srcs)
		select {
		case <-pass.looked:
		case <-ctx.Done():
		}
		if days := repoDaysOf(srcs); days != nil {
			return sumRepoDays(days, from, to), repoStamp(srcs, days, from, to), true
		}
		select {
		case <-pass.done:
		case <-ctx.Done():
			return nil, "reading", false
		}
	}
}

func passRepoDays(srcs []sharedSource) *repoPass {
	repoDays.Lock()
	defer repoDays.Unlock()
	if repoDays.pass != nil {
		return repoDays.pass
	}
	p := &repoPass{looked: make(chan struct{}), done: make(chan struct{})}
	repoDays.pass = p
	go func() {
		defer func() {
			repoDays.Lock()
			repoDays.pass = nil
			repoDays.Unlock()
			close(p.done)
		}()
		by := repoDaysBy()
		read := staleRepoDays(srcs, by)
		close(p.looked)
		if len(read) > 0 {
			readRepoDays(read, by)
		}
	}()
	return p
}

func repoDaysOf(srcs []sharedSource) (days []*repoDay) {
	repoDays.Lock()
	defer repoDays.Unlock()
	for _, s := range srcs {
		d := repoDays.of[s.path]
		if !d.is(s) {
			return nil
		}
		days = append(days, d)
	}
	return days
}

func sumRepoDays(days []*repoDay, from, to string) []RepoUse {
	sum := map[repoUseKey]RepoUse{}
	for _, d := range days {
		for k, v := range d.use {
			if k.date < from || to != "" && k.date > to {
				continue
			}
			k.date = ""
			u, had := sum[k]
			if !had {
				sum[k] = v
				continue
			}
			u.Input += v.Input
			u.Output += v.Output
			u.CacheRead += v.CacheRead
			u.CacheWrite += v.CacheWrite
			u.CacheWrite1h += v.CacheWrite1h
			u.Cost += v.Cost
			u.Priced = u.Priced && v.Priced
			sum[k] = u
		}
	}
	out := make([]RepoUse, 0, len(sum))
	for _, k := range slices.SortedFunc(maps.Keys(sum), repoUseKey.compare) {
		out = append(out, sum[k])
	}
	return out
}

func repoStamp(srcs []sharedSource, days []*repoDay, from, to string) string {
	h := sha256.New()
	fmt.Fprintln(h, from, to)
	by := ""
	for i, d := range days {
		fmt.Fprintln(h, srcs[i].path, d.size, d.mod.UnixNano())
		if d.by != by { // the same for nearly every day
			by = d.by
			fmt.Fprintln(h, by)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func staleRepoDays(srcs []sharedSource, by string) (read []sharedSource) {
	repoDays.Lock()
	defer repoDays.Unlock()
	for _, s := range srcs {
		d := repoDays.of[s.path]
		if !d.is(s) || d.by != by || !d.bad.IsZero() && time.Since(d.bad) > time.Minute {
			read = append(read, s)
		}
	}
	return read
}

func readRepoDays(srcs []sharedSource, by string) {
	cost, alias, cleared := NewCoster(), provider.UsageAlias(), readCleared()
	for _, s := range srcs {
		d := &repoDay{size: s.size, mod: s.mod, by: by}
		if day, ok := readSharedDay(s.path); ok {
			d.use = sumByRepo(day.Calls, s.computer, cost, alias, cleared)
		} else {
			d.bad = time.Now()
		}
		repoDays.Lock()
		if repoDays.of == nil {
			repoDays.of = map[string]*repoDay{}
		}
		repoDays.of[s.path] = d
		repoDays.Unlock()
	}
	all, _ := syncedSources(time.Time{})
	on := make(map[string]bool, len(all))
	for _, s := range all {
		on[s.path] = true
	}
	repoDays.Lock()
	defer repoDays.Unlock()
	maps.DeleteFunc(repoDays.of, func(p string, _ *repoDay) bool { return !on[p] })
}

func (a repoUseKey) compare(b repoUseKey) int {
	return cmp.Or(strings.Compare(a.repo, b.repo), strings.Compare(a.computer, b.computer),
		strings.Compare(a.agent, b.agent), strings.Compare(a.model, b.model))
}

func (d *repoDay) is(s sharedSource) bool {
	return d != nil && d.size == s.size && d.mod.Equal(s.mod)
}

func sumByRepo(calls []SharedCall, computer string, cost func(Record) (float64, bool), alias func(string) string, cleared *clearSet) map[repoUseKey]RepoUse {
	var out map[repoUseKey]RepoUse
	zone := sessions.Local()
	good := map[string]bool{} // whether a repository is named as Key names one
	for i := range calls {
		c := &calls[i]
		if c.Repo == "" || c.IsRejected() || c.IsProbe() || c.Input+c.Output+c.CacheRead+c.CacheWrite == 0 {
			continue
		}
		is, had := good[c.Repo]
		if !had {
			is = gitrepo.Key("https://"+c.Repo) == c.Repo
			good[c.Repo] = is
		}
		r := c.Record
		r.Computer = computer
		if !is || cleared.hides(&r) {
			continue
		}
		k := repoUseKey{r.Time.In(zone).Format(time.DateOnly), computer, c.Repo, ReportedAs(r.Agent), usageModelKey(r.Model, alias)}
		u, had := out[k]
		if !had {
			u = RepoUse{Computer: computer, Repo: c.Repo, Agent: k.agent, Model: k.model, Priced: true}
		}
		usd, priced := cost(r)
		u.Input += r.Input
		u.Output += r.Output
		u.CacheRead += r.CacheRead
		u.CacheWrite += r.CacheWrite
		u.CacheWrite1h += r.CacheWrite1h
		u.Cost += usd
		u.Priced = u.Priced && priced
		if out == nil {
			out = map[repoUseKey]RepoUse{}
		}
		out[k] = u
	}
	return out
}
