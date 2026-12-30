package library

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

type fakeTranslator struct {
	asks, items atomic.Int32
	mu          sync.Mutex
	batches     [][]TranslateItem
	say         func(TranslateItem) string
	reply       func([]TranslateItem) string
	hold        chan struct{}
}

func zhSay(it TranslateItem) string { return "译：" + it.Text }

func sandboxTranslate(t *testing.T, f *fakeTranslator) string {
	t.Helper()
	dir := t.TempDir()
	oldFile, oldTr := translateFile, currentTranslator()
	translateFile = func(lang string) string { return filepath.Join(dir, lang+".json") }
	reset := func() {
		translations.Lock()
		translations.files, translations.asking, translations.rested = nil, nil, nil
		translations.Unlock()
	}
	reset()
	if f != nil {
		SetTranslator(f.call)
	} else {
		SetTranslator(nil)
	}
	t.Cleanup(func() {
		translateFile = oldFile
		SetTranslator(oldTr)
		reset()
	})
	return dir
}

func (f *fakeTranslator) call(ctx context.Context, system, user string) (string, error) {
	f.asks.Add(1)
	var items []TranslateItem
	if err := json.Unmarshal([]byte(user), &items); err != nil {
		return "", err
	}
	f.items.Add(int32(len(items)))
	f.mu.Lock()
	f.batches = append(f.batches, items)
	f.mu.Unlock()
	if f.hold != nil {
		<-f.hold
	}
	if f.reply != nil {
		return f.reply(items), nil
	}
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = f.say(it)
	}
	b, _ := json.Marshal(out)
	return "```json\n" + string(b) + "\n```", nil
}
