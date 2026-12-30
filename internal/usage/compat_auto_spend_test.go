package usage

import (
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
	"testing"
	"time"
)

func keyUSD(keyID string, start time.Time) float64 {
	usd, err := KeySpent(keyID, start, time.Time{})
	if err != nil {
		panic(err)
	}
	return usd
}

func spendHome(t *testing.T) {
	t.Helper()
	reportedHome(t)
	s := settings.Load()
	s.ModelPrices = map[string]settings.ModelPrice{
		"relay/gpt-9": {Input: new(1.0), Output: new(2.0), CacheRead: new(0.0), CacheWrite: new(0.0)},
	}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "sk-a", Chat: "http://127.0.0.1:1/v1", Models: []string{"gpt-9"}}); err != nil {
		t.Fatal(err)
	}
	spendMemo.Lock()
	spendMemo.path, spendMemo.sums, spendMemo.calls = "", nil, nil
	spendMemo.Unlock()
}
