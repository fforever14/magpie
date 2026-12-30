package provider

import (
	"path/filepath"
	"testing"
)

func disabledHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	for _, p := range []Provider{
		{ID: "a", Name: "A", Key: "k", Chat: "http://a.invalid/v1", Models: []string{"claude-fable-5", "m1"}},
		{ID: "b", Name: "B", Key: "k", Chat: "http://b.invalid/v1", Models: []string{"claude-fable-5-mini"}},
	} {
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, g := range []Group{
		{ID: "mix", Name: "Mix", Members: []string{"a/claude-fable-5", "a/m1"}, Routing: Ordered},
		{ID: "fables", Name: "Fables", Members: []string{"a/claude-fable-5", "b/claude-fable-5-mini"}, Routing: Ordered},
	} {
		if err := SaveGroup(g); err != nil {
			t.Fatal(err)
		}
	}
}
