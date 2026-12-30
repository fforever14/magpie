package usage

import (
	"bufio"
	"cmp"
	"encoding/json"
	"os"
	"sort"
	"time"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/sessions"
)

// Load streams complete records from the log.
func Load(since time.Time) []Record {
	mu.Lock()
	loads++
	f, err := os.Open(Path())
	mu.Unlock()
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []Record
	reader := bufio.NewReaderSize(f, 64<<10)
	for {
		b, err := reader.ReadBytes('\n')
		if err != nil {
			break
		}
		var r Record
		if json.Unmarshal(b, &r) == nil && !r.IsProbe() && (since.IsZero() || !r.Time.Before(since)) {
			out = append(out, r)
		}
	}
	return out
}

// LedgerOf is the calls of a period that the filter keeps.
func LedgerOf(p Period, f Filter) Ledgered {
	return LedgerOfAt(p, f, Clock().In(f.loc()))
}

// Ledger is LedgerOf's rows, sum and agents.
func Ledger(p Period, f Filter) (rows []Row, sum Totals, agents []string) {
	l := LedgerOf(p, f)
	return l.Rows, l.Sum, l.Agents
}

// LedgerSeries is the rows of a period summed by hour, day or week.
func LedgerSeries(p Period, rows []Row) (bucket string, pts []SeriesPoint) {
	return ledgerSeriesAt(p, rows, localNow())
}

// Direct is a period's calls the agents made on their own.
func Direct(p Period) Summary {
	now := localNow()
	return directEach(p, now, func(yield func([]Row)) { directRowsEach(p, now, yield) })
}

// Summaries is Summarize(p) and Direct(p) asked at one moment.
func Summaries(p Period) (Summary, Summary) {
	now := localNow()
	return topSummary(p, now, summaryCacheSessions), directEach(p, now, func(yield func([]Row)) { directRowsEach(p, now, yield) })
}

// SummariesWhere is Summaries of the calls f keeps.
func SummariesWhere(p Period, f Filter) (Summary, Summary) {
	if f == (Filter{}) {
		return Summaries(p)
	}
	now := localNow()
	return whereSummary(p, now, f), directEach(p, now, func(yield func([]Row)) {
		directRowsEach(p, now, func(rows []Row) {
			kept := rows[:0]
			for _, r := range rows {
				if f.keepsRecord(&r.Record, r.SessionRole != "", r.Subagent, r.ParentAgent) {
					kept = append(kept, r)
				}
			}
			yield(kept)
		})
	})
}
func direct(p Period, now time.Time, rows []Row) Summary {
	return directEach(p, now, func(yield func([]Row)) { yield(rows) })
}

func directEach(p Period, now time.Time, each func(yield func([]Row))) Summary {
	s := Summary{Period: p, Since: p.Since(now), Bucket: "day", Agents: []Group{}, Models: []Group{}, ProviderKeys: []Group{}, Accounts: []Group{}, CallerKeys: []Group{}, Sessions: []Group{}, Series: []Point{}}
	s.Period = p.shown()
	until := p.Until(now)
	agents, models, accounts, sessions := map[string]*Group{}, map[string]*Group{}, map[string]*Group{}, map[string]*Group{}
	// each row counted once, and its sum added to its groups' in place,
	// as mergeDirectEach's
	own := ownRates{}
	put := func(m map[string]*Group, k string, g Group, d *Totals) {
		if m[k] == nil {
			m[k] = &g
		}
		own.plus(&m[k].Totals, d)
	}
	alias := provider.UsageAlias() // each row priced by its own id already
	each(func(rows []Row) {
		for _, r := range rows {
			if r.Source != "log" || r.IsRejected() || r.Time.Before(s.Since) || after(until, r.Time) {
				continue
			}
			var d Totals
			d.addRow(r)
			own.plus(&s.Totals, &d)
			id := ReportedAs(r.Agent)
			put(agents, id, Group{ID: id}, &d)
			if a := agents[id]; r.Time.After(a.Last) {
				a.Last = r.Time
			}
			key, model := pickedKey(r.Provider, r.Model, r.Served, alias)
			put(models, key, Group{ID: key, Provider: r.Provider, Model: model}, &d)
			if who := r.Account(); who != "" {
				put(accounts, r.Provider+"@"+who, Group{ID: r.Provider + "@" + who, Provider: r.Provider, Account: who}, &d)
			}
			if r.Session != "" {
				put(sessions, id+"|"+r.Session, Group{ID: r.Session, Agent: id}, &d)
			}
		}
	})
	own.done()
	list := func(m map[string]*Group) []Group {
		gs := []Group{}
		for _, g := range m {
			gs = append(gs, *g)
		}
		sort.SliceStable(gs, func(i, j int) bool {
			if a, b := gs[i].Tokens(), gs[j].Tokens(); a != b {
				return a > b
			}
			if gs[i].Calls != gs[j].Calls {
				return gs[i].Calls > gs[j].Calls
			}
			return gs[i].ID < gs[j].ID
		})
		return gs
	}
	s.Agents, s.Models, s.Accounts, s.Sessions = list(agents), list(models), list(accounts), list(sessions)
	s.SessionCount = len(s.Sessions)
	return s
}

func mergeDirect(gw Summary, p Period, now time.Time, rows []Row, n int) Summary {
	return mergeDirectEach(gw, p, now, func(yield func([]Row)) { yield(rows) }, n)
}

func ClaudeSides(list []sessions.Session) {
	var since time.Time
	for _, s := range list {
		start := cmp.Or(s.Start, s.Last)
		if claudeCarried(s) && !start.IsZero() && (since.IsZero() || start.Before(since)) {
			since = start
		}
	}
	if since.IsZero() {
		return
	}
	x := Vias(since.Add(-time.Minute))
	for i := range list {
		if claudeCarried(list[i]) {
			sessions.ClaudeSide(&list[i], LastVia(x.SeenOf(&list[i])))
		}
	}
}

func claudeCarried(s sessions.Session) bool {
	if s.Agent != "claude" {
		return false
	}
	for _, c := range s.Carry {
		if c.Agent == sessions.ClaudeMagpie {
			return true
		}
	}
	return false
}

func LastVia(vs []Via) time.Time {
	var last time.Time
	for _, v := range vs {
		if v.Last.After(last) {
			last = v.Last
		}
	}
	return last
}
