package provider

import (
	"testing"
)

func effortHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, p := range []Provider{
		{ID: "a", Name: "A", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m", "n"}},
		{ID: "or", Name: "OR", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"deepseek/deepseek-r1:free", "odd:high"}},
		{ID: "ol", Name: "Ollama", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"qwen:7b"}},
		{ID: "bd", Name: "Bedrock", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"anthropic.claude-opus-4-v1:0"}},
	} {
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
	}
}
