package provider

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// A magpie from before the models were said (v0.1.7660) imports a share
// that says them as one that doesn't: the format is the one it knows, and
// what it reads of the text, these three, is unchanged.
func TestSharedModelsAndAnOlderMagpie(t *testing.T) {
	shareHome(t, Provider{ID: "mine", Name: "Mine", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"glm-5.3", "own"}})
	if err := SaveGroup(Group{ID: "all", Name: "All", Match: []string{"mine/*"}, Weights: map[string]int{"mine/own": 2}, Routing: Weighted}); err != nil {
		t.Fatal(err)
	}
	s, err := sharedGroup("all")
	if err != nil {
		t.Fatal(err)
	}
	s.Models = []string{"mine/glm-5.3"}
	raw, _ := json.Marshal(s)
	var old struct {
		Magpie  string          `json:"magpie"`
		Version int             `json:"version"`
		Group   json.RawMessage `json:"group"`
	}
	if err := json.Unmarshal(raw, &old); err != nil || old.Magpie != "routing-group" || old.Version != 1 {
		t.Fatalf("reads as %+v %v", old, err)
	}
	s.Models, s.Unnamed = nil, 0
	before, _ := json.Marshal(s)
	if after, _ := json.Marshal(old); string(after) != string(before) {
		t.Errorf("an older magpie reads\n%s\nwant\n%s", after, before)
	}
}

// What doesn't read as models are is left out, and the group is imported.
func TestReadSharedModels(t *testing.T) {
	long := "a/" + strings.Repeat("x", 300)
	for _, c := range []struct {
		say     string
		models  []string
		unnamed int
	}{
		{``, nil, 0},
		{`,"models":["a/x","b/y/z"],"unnamed":3`, []string{"a/x", "b/y/z"}, 3},
		{`,"models":["a/x","a/x","x","a/*","a/b c","a/\u001b[31m","` + long + `"],"unnamed":-3`, []string{"a/x"}, 0},
		{`,"models":"a/x","unnamed":"3"`, nil, 0},
		{`,"models":[1,"a/x"],"unnamed":1.5`, nil, 0},
		{`,"models":{"a":1},"unnamed":null`, nil, 0},
	} {
		s, err := ReadShared(`{"magpie":"routing-group","version":1,"group":{"name":"G","match":["a/*"]}` + c.say + `}`)
		if err != nil || s.Group.Name != "G" || !slices.Equal(s.Models, c.models) || s.Unnamed != c.unnamed {
			t.Errorf("%s: %q %d %+v %v", c.say, s.Models, s.Unnamed, s.Group, err)
		}
	}
}

// Which of the sharer's models one here is: whose it is says nothing, and
// neither do its case, its punctuation, a maker's name in front, a date or
// a context window behind (@1m). A version, a word of its own and a vendor's code
// name do.
func TestSharedModelIsTheSame(t *testing.T) {
	for _, c := range []struct {
		shared, here string
		same         bool
	}{
		{"theirs/deepseek-v4", "deepseek-v4", true},
		{"bailian-token-plan/qwen4-max", "Qwen4-Max", true},
		{"openrouter/deepseek/deepseek-v4", "deepseek-v4", true},
		{"theirs/deepseek-v4", "deepseek/deepseek-v4", true},
		{"theirs/glm-5.3", "glm-5-3", true},
		{"theirs/glm-5.3", "zhipu/GLM_5.3", true},
		{"theirs/deepseek-v4.1-flash", "deepseek-v4.1-flash@1m", true},
		{"theirs/deepseek-v4.1-flash", "deepseek-v4-1-flash-261017", true},
		{"theirs/glm-5.3", "glm-5.2", false},
		{"theirs/glm-5.3", "glm-5", false},
		{"theirs/glm-5.3", "glm-5.3-flash", false},
		{"theirs/qwen4-max", "qwen4-max-preview", false},
		{"theirs/minimax-m4", "minimax-m4-highspeed", false},
		{"theirs/qwen4-max", "qmodel_latest", false},
		{"openrouter/deepseek/deepseek-v4", "deepseek", false},
	} {
		shareHome(t, Provider{ID: "mine", Name: "Mine", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{c.here}})
		want := 0
		if c.same {
			want = 1
		}
		// as a member, and as what a pattern matched
		for _, s := range []SharedGroup{{Group: Group{Members: []string{c.shared}}}, {Group: Group{Match: []string{"theirs/*"}}, Models: []string{c.shared}}} {
			if here, of := sharedHereCount(s); here != want || of != 1 {
				t.Errorf("%s with %s here: %d of %d, want %d", c.shared, c.here, here, of, want)
			}
		}
	}
}

// sharedHereCount is what SharedHere was: how many of the models s names
// this magpie serves now, and of how many.
func sharedHereCount(s SharedGroup) (here, of int) {
	at := modelsHere()
	members, matched := sharedNames(s)
	for _, m := range slices.Concat(members, matched) {
		if at.serves(m) {
			here++
		}
	}
	return here, len(members) + len(matched)
}
