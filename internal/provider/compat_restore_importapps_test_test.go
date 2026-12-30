package provider

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func sqliteFixture(t *testing.T, path string, stmts ...string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o700)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

func itemsOf(t *testing.T, id string) map[string]AppImport {
	t.Helper()
	for _, s := range ImportSources() {
		if s.ID == id {
			if !s.Found || s.Error != "" {
				t.Fatalf("%s: found %v, %s", id, s.Found, s.Error)
			}
			out := map[string]AppImport{}
			for _, it := range s.Items {
				out[it.Ref] = it
			}
			return out
		}
	}
	t.Fatalf("no source %s", id)
	return nil
}

func FromPresetKey(t *testing.T, id, key string) Provider {
	p, err := FromPreset(id)
	if err != nil {
		t.Fatalf("no preset %s", id)
	}
	p.Key = key
	return p
}
