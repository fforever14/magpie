package provider

import (
	"encoding/json"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/termsafe"
	"slices"
	"strings"
)

// SharedModelsMost is how many models a shared text's Models lists at
// most; one past it reads as so many more Unnamed.
const SharedModelsMost = 200

// modelLongest is the longest a model of SharedGroup.Models is
const modelLongest = 200

// listedModel is whether ref reads as a model in SharedGroup.Models.
func listedModel(ref string) bool {
	pid, id, ok := strings.Cut(ref, "/")
	return ok && pid != "" && id != "" && len(ref) <= modelLongest && !strings.ContainsAny(ref, " \t\r\n<>\"*") && termsafe.Line(ref) == ref
}

// readModels reads SharedGroup's Models and Unnamed off a shared text. They
// are for showing alone, so what doesn't read as they do is left out, and
// never keeps the group from being imported.
func (s *SharedGroup) readModels(models, unnamed json.RawMessage) {
	var refs []string
	if json.Unmarshal(models, &refs) == nil {
		refs = slices.DeleteFunc(cleanList(refs), func(ref string) bool { return !listedModel(ref) })
		s.Models = refs[:min(len(refs), SharedModelsMost)]
	}
	if json.Unmarshal(unnamed, &s.Unnamed) != nil || s.Unnamed < 0 {
		s.Unnamed = 0
	}
}

// sharedNames are the models shared group s names: its members, then those
// its patterns matched for the one who shared it (Models), each once. Its
// patterns are none of them.
func sharedNames(s SharedGroup) (members, matched []string) {
	members, match := sharedModels(s.Group)
	if len(match) == 0 {
		return members, nil
	}
	return members, slices.DeleteFunc(cleanList(s.Models), func(m string) bool { return !listedModel(m) || slices.Contains(members, m) })
}

// heldModels are this magpie's models, to tell whether it serves one a
// shared group names.
type heldModels struct {
	entries []Entry
	all     []Group
	off     func(pid, model string) bool
	ids     map[string]bool // by id
	same    map[string]bool // by the model each is (entryGroupOf)
}

func modelsHere() heldModels {
	h := heldModels{entries: providerEntries(), all: Groups(), off: disabledNow(), ids: map[string]bool{}, same: map[string]bool{}}
	as := settings.Ref().ModelSameAs
	for _, e := range h.entries {
		h.ids[e.ID] = true
		if e.Group == "" {
			h.same[entryGroupOf(e, as)] = true
		}
	}
	return h
}

// serves is whether model m of a shared group can be asked here now. Whose
// it was says nothing: provider ids differ from one user to the next, so
// what counts is the model's own id, after the first "/", read as the
// groups magpie finds read it (AutoGroupOf). The same are another case or
// punctuation, a maker's name in front (OpenRouter's deepseek/deepseek-v4),
// a date or a context window (@1m) behind; not the same are another version, a
// -preview, a -highspeed, or a code name of a vendor's own that models.dev
// doesn't know (Qoder's qmodel_latest: which model that is only its own
// list says, so PublicShare says it by the model's public name).
func (h heldModels) serves(m string) bool {
	m = CanonicalRef(strings.TrimPrefix(strings.TrimSpace(m), "magpie/"))
	m, _ = MemberAccount(m) // another magpie's account, never this one's
	m, _ = memberEffortIn(h.entries, m)
	pid, id, ok := strings.Cut(m, "/")
	switch {
	case !ok:
		return false
	case pid+"/" == GroupPrefix:
		return memberHere(h.entries, h.all, m) != ""
	case h.ids[m] || h.same[AutoGroupOf(pid, id)]:
		return true
	case h.off(pid, id):
		return false
	}
	// one its provider here serves and doesn't list
	p, err := Find(pid)
	return err == nil && p.On() && isModel(h.entries, m)
}
