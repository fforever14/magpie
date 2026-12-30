package gui

import (
	"bytes"
	"context"
	"github.com/yetone/magpie/internal/davsync"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func archiveHome(t *testing.T, f fakeArchive) http.Handler {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	os.MkdirAll(filepath.Join(h, "Downloads"), 0o700)
	was := archiveBucket
	archiveBucket = func() (archiveStore, bool) { return f, true }
	t.Cleanup(func() { archiveBucket = was })
	return Handler(nil, nil)
}

type fakeArchive struct {
	objs map[string][]byte
	size int64
}

const archiveObject = "archive/2026-10-02/101010-00000000000000aa.json"

func (f fakeArchive) Open(_ context.Context, name string) (io.ReadCloser, int64, error) {
	b, ok := f.objs[name]
	if !ok {
		return nil, 0, davsync.ErrNoObject
	}
	if f.size != 0 {
		return io.NopCloser(bytes.NewReader(b)), f.size, nil
	}
	return io.NopCloser(bytes.NewReader(b)), int64(len(b)), nil
}
