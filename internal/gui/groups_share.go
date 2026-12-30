package gui

import (
	"encoding/json"
	"github.com/yetone/magpie/internal/provider"
	"net/http"
	"strings"
)

// Importing a routing group as data (internal/provider/group_share.go):
// the Routing page's import, as actions of POST /api/groups/{action}. A
// group arrives pasted as text (Copy as text in its menu, or a file the
// page reads and sends as its text): nothing is fetched, and nothing is
// shared — sharing on usemagpie.ai is gone.

// groupShareBody is what those actions read of the request, beside the
// group's id (Group.ID) and the group's text (Text).
type groupShareBody struct {
	// preview, import: the members the user sent elsewhere ("" left out),
	// by the member the shared group names (provider.ImportShared); one
	// this magpie has none of and the user said nothing of goes to the
	// nearest model here (provider.WithNear)
	Use map[string]string `json:"use"`
	// preview, import: the group of the user's it replaces, by id
	Into string `json:"into"`
}

// previewJSON is preview's answer: the shared group read (Text, as
// import takes it), and what importing it would make here.
type previewJSON struct {
	Text   string                `json:"text"`
	Plan   provider.ImportPlan   `json:"plan"`
	Shared *provider.SharedGroup `json:"shared"`
}

// useFor is what shared group s is imported with: the user's picks (use),
// the nearest model for a member that isn't here, and for a pattern whose
// provider isn't, over, what the group it replaces has for it
// (provider.replacedPatterns, read from the group itself).
func useFor(s provider.SharedGroup, use map[string]string, over bool) map[string]string {
	return provider.WithPatterns(s, provider.WithNear(s, use), nil, over)
}

func importShared(s provider.SharedGroup, use map[string]string, over bool) (provider.Imported, error) {
	return provider.ImportShared(s, useFor(s, use, over), over)
}

// wordedPaste is s as it is taken here, pasted as text: named and noted as
// it says itself; over, the group it replaces keeps its own name and note.
func wordedPaste(s provider.SharedGroup, over bool) provider.SharedGroup {
	name, note := strings.TrimSpace(s.Group.Name), s.Group.Note
	if over {
		for _, g := range provider.Groups() {
			if g.ID == s.Group.ID && !g.Auto && !g.Hidden {
				if g.Name != name {
					name = g.Name
				}
				if g.Note != note {
					note = g.Note
				}
			}
		}
	}
	return s.Worded(name, note)
}

// groupShareAction answers the import actions; false for any other.
func groupShareAction(rw http.ResponseWriter, r *http.Request, action, text string, replace bool, b groupShareBody) bool {
	switch action {
	case "preview":
		s, err := provider.ReadShared(text)
		if err != nil {
			fail(rw, err)
			return true
		}
		over := replace
		if b.Into != "" {
			s.Group.ID, over = b.Into, true
		}
		s = wordedPaste(s, over)
		out := previewJSON{Text: mustJSON(s), Plan: provider.PlanImport(s, useFor(s, b.Use, over), over), Shared: &s}
		writeJSON(rw, out)
	case "import":
		s, err := provider.ReadShared(text)
		if err != nil {
			fail(rw, err)
			return true
		}
		over := replace
		if b.Into != "" {
			s.Group.ID, over = b.Into, true
		}
		s = wordedPaste(s, over)
		res, err := importShared(s, b.Use, over)
		if err != nil {
			fail(rw, err)
			return true
		}
		st := groupsState()
		st.Imported = &res
		writeJSON(rw, st)
	default:
		return false
	}
	return true
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
