package library

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Bundle is the library as a backup carries it to another computer: the
// instruction sets and the one on, what each agent gets besides, the MCP
// servers, the skills with their files and the subagents. What magpie
// wrote into each agent (Applied, the subagents' files among it) is this
// computer's own and stays out. It is made the
// same way every time — no times, everything in order — so two computers
// with the same library carry the same bundle.
type Bundle struct {
	// V is the bundle format's version. Collect always sets it; a bundle
	// without it is from a magpie of the older, wider Library (it had
	// instructions, hooks, subagents and the rest), and Put refuses it:
	// mixed with a slim Library in one sync folder, its missing parts
	// would be taken for deletions (SLIMMING #4, 修订 D).
	V int `json:"v,omitempty"`
	// Memory is the digest selection the source machine keeps (memory.go):
	// which agents get the digest, or that none does (NoMemory). Collect
	// always sets it, so a field that is missing is an older bundle's, and
	// one that is present but empty is an explicit nothing — Put tells
	// them apart, and applies what is there (M2/修订).
	Memory *MemorySettings   `json:"memory,omitempty"`
	MCP    []*Server         `json:"mcp"`
	Skills []*CarriedSkill   `json:"skills"`
	Icons  map[string]string `json:"icons,omitempty"`
	// SkillGroups are the groups the user made of the skills (#791), in
	// the order the page shows them. nil in a bundle from a magpie before
	// they were carried (#8410): Put keeps this computer's then. Collect
	// always sets it, empty too, so taking the last one out is carried.
	SkillGroups *[]SkillGroup `json:"skillGroups,omitempty"`
	// NoAgents says the Library was told by a magpie whose page shows no
	// agent (a container, a NAS, gateway mode; Shared): its skills and
	// prompts are ticked for none there, and a magpie that takes them
	// gives one ticked for none to the agents a new one goes to (Borrow).
	NoAgents bool `json:"noAgents,omitempty"`
	// Without are the parts the bundle leaves out (PartSkills, PartMCP):
	// Put keeps this computer's (carry_parts.go).
	Without []string `json:"without,omitempty"`
}

// CarriedSkill is a skill with its folder's files.
type CarriedSkill struct {
	Name   string            `json:"name"`
	Source *Source           `json:"source,omitempty"`
	Agents []string          `json:"agents"`
	Files  map[string][]byte `json:"files"`          // by path in the folder, with /
	Exec   []string          `json:"exec,omitempty"` // the files that run
	Left   []string          `json:"left,omitempty"` // files too big to carry
	// Called is the name its SKILL.md gives, when that isn't Name
	Called string `json:"called,omitempty"`
	// Note is the user's note on it (Skill.Note)
	Note string `json:"note,omitempty"`
	// Router is Skill.Router: direct, kept out of the skill router
	Router string `json:"router,omitempty"`
	// From is the repository the skill was traced to on the computer that
	// made the bundle (Skill.From, skill_from.go), when it isn't a source
	// the skill carries itself: the lock, a checkout, CC Switch's record or
	// an install-again there. What traced it is that computer's own files,
	// so without this the other computer groups the skill under "this
	// computer". Bundles from before this have none.
	From string `json:"from,omitempty"`
	// Fetch is a skill carried as its source (skill_carry.go): the other
	// computer fetches it from there, at the version Hash names (Commit
	// too, for a git repository's), and Files are only what fit, standing
	// in until then. A magpie from before this leaves it out and writes
	// the files, as it did.
	Fetch  bool   `json:"fetch,omitempty"`
	Hash   string `json:"hash,omitempty"`
	Commit string `json:"commit,omitempty"`
	// Calls is Skill.Calls: the skills of its source it calls, for the
	// other computer's page to name too
	Calls []SkillCall `json:"calls,omitempty"`
}

// A skill's file bigger than maxCarried is left out, and so are the
// biggest once the skills come to maxCarriedAll. A skill's own files go
// with it, its scripts and its templates (a PowerPoint template with its
// pictures is several MB), but a sync reads at most 64 MiB of a backup
// (davsync), and a skill's bytes are base64 twice in one (the bundle's
// JSON, then the sealed envelope's): 32 MiB of files is about 57 MiB.
const (
	maxCarried    = 16 << 20
	maxCarriedAll = 32 << 20
)

// Collect is the library as it is now; nil when there is none yet.
func Collect() (*Bundle, error) {
	b := &Bundle{V: bundleV}
	mu.Lock()
	defer mu.Unlock()
	if _, err := os.Stat(path()); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil { // there, but unknown: never carried as no library (#2269)
		return nil, err
	}
	l, err := load()
	if err != nil {
		return nil, err
	}
	b.MCP, b.Skills, b.Icons = []*Server{}, []*CarriedSkill{}, l.Icons
	// the digest selection rides along, always named: a target machine
	// that collects none is told apart from one that ticked none (memory.go)
	mem := l.Memory
	mem.Agents = orNone(slices.Sorted(slices.Values(mem.Agents)))
	b.Memory = &mem
	// a server kept to this computer stays out; another computer's by its
	// name, which a sync brought, goes on as it came (mcp_local.go)
	for _, s := range sorted(l.carriedServers(), func(s *Server) string { return s.Name }) {
		// magpie's own by name, each computer's own binary; a server
		// started its own way here goes with the synced start (mcp_here.go)
		c := *carried(carriedStart(s))
		c.OwnIcon = "" // its picture is this computer's (server_icon.go)
		c.Agents = orNone(slices.Sorted(slices.Values(s.Agents)))
		b.MCP = append(b.MCP, &c)
	}
	skills := sorted(slices.Clone(l.Skills), func(s *Skill) string { return s.Name })
	// a skill carried as its source (skill_carry.go) takes only the room
	// the ones carried as their files leave
	var asFiles, asSource []*Skill
	dirs, sdirs := []string{}, []string{}
	for _, s := range skills {
		if l.bySource(s) {
			asSource, sdirs = append(asSource, s), append(sdirs, realDir(skillDir(s.Name)))
		} else {
			asFiles, dirs = append(asFiles, s), append(dirs, realDir(skillDir(s.Name)))
		}
	}
	read := readSkills(dirs)
	carried := map[string]*CarriedSkill{}
	for i, c := range readSkillsMax(sdirs, maxCarried, maxCarriedAll) {
		s := asSource[i]
		c.Fetch, c.Hash, c.Commit = true, s.Hash, s.Commit
		carried[s.Name] = c
	}
	for i, c := range read {
		carried[asFiles[i].Name] = c
	}
	for _, s := range skills {
		missing(carried[s.Name], s)
	}
	tr := &tracer{}
	for _, s := range skills {
		c := carried[s.Name]
		if s.Source == nil || s.Source.Kind == "folder" {
			c.From = tr.repoOf(s)
		}
		c.Name, c.Source, c.Agents, c.Called, c.Note, c.Router = s.Name, carriedSource(s), orNone(slices.Sorted(slices.Values(s.Agents))), s.Called, s.Note, s.Router
		c.Calls = s.Calls
		b.Skills = append(b.Skills, c)
	}
	// in the library's own order, the page's: the same library carries
	// the same list
	groups := l.skillGroups()
	b.SkillGroups = &groups
	return b, nil
}

func sorted[T any](xs []T, key func(T) string) []T {
	return slices.SortedFunc(slices.Values(xs), func(a, b T) int { return strings.Compare(key(a), key(b)) })
}

func orNone(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}

// readSkills is each skill folder's files, without what isn't part of the
// skill (SkipInSkill) or what installing its dependencies wrote
// (fromInstall); lock files stay so another computer can rebuild them.
// What goes is chosen smallest first across every skill, so the text of
// them all comes before any big file.
func readSkills(dirs []string) []*CarriedSkill { return readSkillsMax(dirs, maxCarried, maxCarriedAll) }

// readSkillsMax is readSkills with a file's and the whole's budget given.
func readSkillsMax(dirs []string, perFile, all int64) []*CarriedSkill {
	type file struct {
		skill  int
		rel, p string
		size   int64
		runs   bool
	}
	var files []file
	out := make([]*CarriedSkill, len(dirs))
	for i, dir := range dirs {
		out[i] = &CarriedSkill{Files: map[string][]byte{}}
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if p != dir && skipSkillEntry(d.Name(), d.IsDir()) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if p != dir && fromInstall(d.Name(), d.IsDir(), false) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() || d.Name() == marker {
				return nil
			}
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			files = append(files, file{i, filepath.ToSlash(rel), p, fi.Size(), fi.Mode().Perm()&0o111 != 0})
			return nil
		})
	}
	// smallest first, and the same order for the same files every time
	slices.SortFunc(files, func(a, b file) int {
		return cmp.Or(cmp.Compare(a.size, b.size), cmp.Compare(a.skill, b.skill), strings.Compare(a.rel, b.rel))
	})
	budget := all
	for _, f := range files {
		c := out[f.skill]
		if f.size > perFile || f.size > budget {
			c.Left = append(c.Left, f.rel)
			continue
		}
		data, err := os.ReadFile(f.p)
		if err != nil {
			continue
		}
		if n := int64(len(data)); n > perFile || n > budget { // grew since
			c.Left = append(c.Left, f.rel)
			continue
		}
		budget -= int64(len(data))
		c.Files[f.rel] = data
		if f.runs {
			c.Exec = append(c.Exec, f.rel)
		}
	}
	for _, c := range out {
		slices.Sort(c.Exec)
		slices.Sort(c.Left)
	}
	return out
}

// check refuses a bundle that would write outside the library: a name
// that isn't one, a file's path that climbs out of its skill.
// bundleV is the bundle format this build collects.
const bundleV = 2

// CheckVersion is check's version gate alone, for a caller that applies
// other parts of a backup before the library: it refuses an old or newer
// bundle before anything of the backup is put in.
func (b *Bundle) CheckVersion() error {
	switch {
	case b.V == 0:
		return errors.New("the library in this backup is from a magpie of the older format: since the Library was slimmed it is refused whole, so nothing of the backup is applied — set the library up anew, or copy its skills and MCP servers over by hand")
	case b.V < 0:
		return fmt.Errorf("the library in this backup names a bundle format that isn't one (%d, this one reads %d): it is refused whole", b.V, bundleV)
	case b.V > bundleV:
		return fmt.Errorf("the library in this backup is from a newer magpie (format %d, this one reads %d): update magpie first", b.V, bundleV)
	}
	return nil
}

func (b *Bundle) check() error {
	if err := b.CheckVersion(); err != nil {
		return err
	}
	for _, s := range b.MCP {
		if s == nil {
			return fmt.Errorf("an empty server")
		}
		if err := s.check(); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, s := range b.Skills {
		if s == nil {
			return fmt.Errorf("an empty skill")
		}
		if err := checkName("skill", s.Name); err != nil {
			return err
		}
		if seen[s.Name] {
			return fmt.Errorf("the skill %s twice", s.Name)
		}
		seen[s.Name] = true
		for _, rel := range slices.Concat(slices.Collect(maps.Keys(s.Files)), s.Left) {
			if !localFile(rel) {
				return fmt.Errorf("skill %s: %q is not a file in its folder", s.Name, rel)
			}
		}
	}
	return nil
}

// localFile reports whether rel, with /, names a file inside a folder:
// not absolute, no .., no \ to be read as a separator elsewhere.
func localFile(rel string) bool {
	return rel != "" && !strings.ContainsAny(rel, "\\:\x00") && filepath.IsLocal(filepath.FromSlash(rel)) &&
		!slices.Contains(strings.Split(rel, "/"), "..")
}

// WithoutSecrets empties the values of the servers' environment variables,
// headers and tools' default arguments that secret says hold one; their
// names stay, to be filled in.
func (b *Bundle) WithoutSecrets(secret func(string) bool) {
	// billion-context.json holds no keys (bili takes a key's variable or
	// its own store's name), except a storage DSN's password: a file
	// naming one stays out, kept on each computer as it is
	for i, s := range b.MCP {
		c := *s
		c.Env, c.Headers = blank(s.Env, secret), blank(s.Headers, secret)
		c.ToolDefaults = s.ToolDefaults.Blank(secret)
		c.Accounts = nil
		for _, a := range s.Accounts {
			a.Headers = blank(a.Headers, secret)
			c.Accounts = append(c.Accounts, a)
		}
		// an OAuth app's secret is a key too; its client ID isn't
		if s.OAuth != nil && s.OAuth.ClientSecret != "" {
			a := *s.OAuth
			a.ClientSecret = ""
			c.OAuth = &a
		}
		b.MCP[i] = &c
	}
}

func blank(m map[string]string, secret func(string) bool) map[string]string {
	if m == nil {
		return nil
	}
	out := map[string]string{}
	for k, v := range m {
		if secret(k) {
			v = ""
		}
		out[k] = v
	}
	return out
}

// WithSecrets is b with the values WithoutSecrets emptied filled from the
// servers of the same name in have, so a bundle made without keys doesn't
// take away the ones kept here.
func (b *Bundle) WithSecrets(have *Bundle, secret func(string) bool) *Bundle {
	if have == nil {
		return b
	}
	out := *b
	out.MCP = nil
	for _, s := range b.MCP {
		c := *s
		i := slices.IndexFunc(have.MCP, func(h *Server) bool { return h.Name == s.Name })
		if i >= 0 {
			c.Env, c.Headers = filled(s.Env, have.MCP[i].Env, secret), filled(s.Headers, have.MCP[i].Headers, secret)
			c.ToolDefaults = s.ToolDefaults.Filled(have.MCP[i].ToolDefaults, secret)
			c.Accounts = nil
			for _, a := range s.Accounts {
				if j := slices.IndexFunc(have.MCP[i].Accounts, func(h Account) bool { return h.ID == a.ID }); j >= 0 {
					a.Headers = filled(a.Headers, have.MCP[i].Accounts[j].Headers, secret)
				}
				c.Accounts = append(c.Accounts, a)
			}
			// the same app's secret, kept here
			if h := have.MCP[i].OAuth; s.OAuth != nil && s.OAuth.ClientSecret == "" && h != nil && h.ClientID == s.OAuth.ClientID {
				a := *s.OAuth
				a.ClientSecret = h.ClientSecret
				c.OAuth = &a
			}
		}
		out.MCP = append(out.MCP, &c)
	}
	return &out
}

func filled(m, have map[string]string, secret func(string) bool) map[string]string {
	if m == nil {
		return nil
	}
	out := maps.Clone(m)
	for k, v := range m {
		if v == "" && secret(k) && have[k] != "" {
			out[k] = have[k]
		}
	}
	return out
}

// Put makes the library what b says — its instructions, servers and
// skills in place of the ones here — and writes it into the agents, which
// keep whatever of theirs isn't magpie's. The skills are written aside
// first, and only once all of them are there does any go in; a skill
// replaced or taken out is kept with the backups, and so is an
// instructions file that changes. A skill that comes linked to a folder
// this computer has too is linked to it; else it comes as its files. A
// skill whose files are as they are here is left alone. The subagents
// replace the ones here too, unless b is from a magpie that didn't carry
// them.
func Put(b *Bundle) (*Result, error) {
	if err := b.check(); err != nil {
		return nil, err
	}
	var fetchS []string
	var skProblems []Problem
	res, err := change(func(l *Library) error {
		fetchS, skProblems = nil, nil
		if err := os.MkdirAll(skillsDir(), 0o755); err != nil {
			return err
		}
		stage, err := os.MkdirTemp(Dir(), ".incoming-") // beside skills, to be renamed in
		if err != nil {
			return err
		}
		defer os.RemoveAll(stage)
		// a bundle that leaves the skills out keeps this computer's
		// (Leaving, carry_parts.go)
		if !b.Leaves(PartSkills) {
			keep, link := map[string]bool{}, map[string]string{}
			// a skill carried as its source (skill_carry.go)
			bySrc := map[string]*fromSource{}
			// this computer's own folder for one from another's (skill_os.go)
			ownSrc := map[string]*Source{}
			for _, s := range b.Skills {
				if own, linked := l.ownFolder(s); own != nil {
					ownSrc[s.Name] = own
					if linked {
						if linksTo(skillDir(s.Name), own.Dir) {
							keep[s.Name] = true
						} else {
							link[s.Name] = own.Dir
						}
						continue
					}
				}
				p := l.fromSourceHere(s)
				if p != nil {
					bySrc[s.Name] = p
					if p.keep {
						keep[s.Name] = true
						continue
					}
				}
				// the same files from the same source, or into this
				// computer's own copy of a folder
				if cur := l.skill(s.Name); cur != nil && (sameSource(cur.Source, s.Source) || ownSrc[s.Name] != nil) {
					if have := readSkills([]string{realDir(skillDir(s.Name))})[0]; sameFiles(have, s) {
						keep[s.Name] = true
						continue
					}
				}
				if src := s.Source; src != nil && src.Kind == "folder" && src.Dir != "" && isDir(src.Dir) {
					if to, err := os.Readlink(skillDir(s.Name)); err == nil && filepath.Clean(to) == filepath.Clean(src.Dir) {
						keep[s.Name] = true
					} else {
						link[s.Name] = src.Dir
					}
					continue
				}
				if err := writeSkill(filepath.Join(stage, s.Name), s); err != nil {
					return fmt.Errorf("skill %s: %w", s.Name, err)
				}
				if err := keepLeft(filepath.Join(stage, s.Name), realDir(skillDir(s.Name)), s); err != nil {
					return fmt.Errorf("skill %s: %w", s.Name, err)
				}
				if p != nil {
					p.whole(filepath.Join(stage, s.Name), s)
				}
			}

			// every skill's files are ready: out with the old ones
			aside := filepath.Join(BackupDir(), time.Now().Format("2006-01-02_15-04-05.000"), "skills")
			out := func(name string) error {
				p := skillDir(name)
				fi, err := os.Lstat(p)
				if err != nil {
					return nil
				}
				if linkEntry(fi) {
					return os.Remove(p) // a folder of the user's: only the link goes
				}
				if err := os.MkdirAll(aside, 0o700); err != nil {
					return err
				}
				return move(p, filepath.Join(aside, name))
			}
			for _, s := range l.Skills {
				if !keep[s.Name] {
					if err := out(s.Name); err != nil {
						return err
					}
				}
			}
			skills := []*Skill{}
			for _, s := range b.Skills {
				// turned off here stays off here: that is this computer's own
				off := l.skill(s.Name) != nil && l.skill(s.Name).OffHere
				n := &Skill{Name: s.Name, Source: s.Source, Agents: slices.Clone(orNone(s.Agents)), OffHere: off, Called: s.Called, Note: s.Note, Router: s.Router, Calls: s.Calls}
				// where it came from: the other computer's trace, else what
				// this one has found itself (Group again) for the same skill,
				// which a bundle from before From was carried says nothing of
				n.From = s.From
				if own := ownSrc[s.Name]; own != nil {
					n.Source, n.Shared = own, s.Source
				}
				if cur := l.skill(s.Name); cur != nil && sameSource(cur.Source, n.Source) {
					if n.From == "" {
						n.From = cur.From
					}
					n.Gone = cur.Gone // kept on this computer only
					n.Home = cur.Home // where it was in this computer's agents
					if keep[s.Name] {
						// the same files: what was fetched is still known
						n.Hash, n.Own, n.Commit = cur.Hash, cur.Own, cur.Commit
					}
				}
				if len(s.Left) > 0 {
					dir := filepath.Join(stage, s.Name)
					if keep[s.Name] {
						dir = realDir(skillDir(s.Name))
					}
					n.Missing = notIn(dir, s.Left)
				}
				if p := bySrc[s.Name]; p != nil {
					n.Hash, n.Own, n.Commit, n.Pending = p.hash, p.own, p.commit, p.pending
					if p.fetch {
						fetchS = append(fetchS, s.Name)
					}
					if p.changed {
						skProblems = append(skProblems, changedHere(s.Name))
					}
				}
				skills = append(skills, n)
				if keep[s.Name] {
					continue
				}
				if err := out(s.Name); err != nil { // one of no skill's, in the way
					return err
				}
				if dir, ok := link[s.Name]; ok {
					if err := dirLink(dir, skillDir(s.Name)); err != nil {
						if err := copyDir(dir, skillDir(s.Name)); err != nil {
							return err
						}
					}
					continue
				}
				if err := os.Rename(filepath.Join(stage, s.Name), skillDir(s.Name)); err != nil {
					return err
				}
			}
			l.Skills = skills
		}

		if !b.Leaves(PartMCP) {
			l.putServers(b.MCP)
			l.Icons = maps.Clone(b.Icons)
		}
		// after the skills are in: a group keeps only the
		// skills there are here
		if b.SkillGroups != nil {
			l.putSkillGroups(*b.SkillGroups)
		}
		// the digest selection of the source machine, when it came: an
		// empty one is an explicit none, not an older bundle's missing
		// field (Memory is a pointer). The digest blocks follow right
		// after, from the sync that runs once the library is saved.
		if b.Memory != nil {
			l.Memory = *b.Memory
		}
		return nil
	})
	if err == nil {
		res.Problems = append(res.Problems, skProblems...)
		fetchSkills(fetchS, res)
		if b.SkillGroups != nil && len(fetchS) > 0 {
			if err := regroupFetched(*b.SkillGroups); err != nil {
				res.Problems = append(res.Problems, Problem{What: "skill groups", Error: err.Error()})
			}
		}
	}
	return res, err
}

// sameSource is whether two skills come from one place, whoever installed
// them (Source.Anonymous).
func sameSource(a, b *Source) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, y := *a, *b
	x.Anonymous, y.Anonymous = false, false
	return x == y
}

// sameFiles reports whether a folder here has what c carries.
func sameFiles(have, c *CarriedSkill) bool {
	return maps.EqualFunc(have.Files, c.Files, bytes.Equal) && slices.Equal(have.Exec, sorted(c.Exec, func(s string) string { return s }))
}

// writeSkill writes a carried skill's files into a new folder.
func writeSkill(dir string, s *CarriedSkill) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, rel := range slices.Sorted(maps.Keys(s.Files)) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if slices.Contains(s.Exec, rel) {
			mode = 0o755
		}
		if err := os.WriteFile(p, s.Files[rel], mode); err != nil {
			return err
		}
	}
	return nil
}

// keepLeft copies into a skill being put (at dir) the files the other
// computer left out as too big to carry that the skill here has, so it
// is put with them, not without.
func keepLeft(dir, here string, s *CarriedSkill) error {
	for _, rel := range s.Left {
		if _, ok := s.Files[rel]; ok {
			continue
		}
		from := filepath.Join(here, filepath.FromSlash(rel))
		fi, err := os.Lstat(from)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		to := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		in, err := os.Open(from)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fi.Mode().Perm())
		if err == nil {
			_, err = io.Copy(out, in)
			err = errors.Join(err, out.Close())
		}
		in.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// Changed is when the library was last changed: library.json, or a file
// of its own (links not followed), or billion-context.json or Claude
// Code's plugin records, which a sync carries with it. A download being
// probed and an install being put together (.downloads, .installing) are
// magpie's work, not a change: a probe's download stays a quarter of an
// hour, and would be walked and taken for one at every check.
func Changed() time.Time {
	var t time.Time
	if fi, err := os.Stat(path()); err == nil {
		t = fi.ModTime()
	}
	filepath.WalkDir(Dir(), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && (p == downloadsDir() || p == staging()) {
			return filepath.SkipDir
		}
		if fi, err := d.Info(); err == nil && fi.ModTime().After(t) {
			t = fi.ModTime()
		}
		return nil
	})
	return t
}
