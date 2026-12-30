package provider

import (
	"github.com/yetone/magpie/internal/probelog"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
)

func probeRows(t *testing.T) func() []probelog.Row {
	t.Helper()
	var mu sync.Mutex
	var rows []probelog.Row
	sink, tr := probelog.Sink, http.DefaultClient.Transport
	probelog.Sink = func(r probelog.Row) { mu.Lock(); rows = append(rows, r); mu.Unlock() }
	next := tr
	if next == nil {
		next = http.DefaultTransport
	}
	http.DefaultClient.Transport = probelog.Transport(next)
	t.Cleanup(func() { probelog.Sink, http.DefaultClient.Transport = sink, tr })
	return func() []probelog.Row {
		mu.Lock()
		defer mu.Unlock()
		return append([]probelog.Row(nil), rows...)
	}
}

func probeHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
}
