package provider

import (
	"encoding/json"
	"github.com/yetone/magpie/internal/plugin"
	"os"
	"path/filepath"
	"testing"
)

func writePluginAuth(t *testing.T, m map[string]any) {
	t.Helper()
	b, _ := json.Marshal(m)
	if err := os.MkdirAll(filepath.Dir(plugin.AuthPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plugin.AuthPath(), b, 0o600); err != nil {
		t.Fatal(err)
	}
}
