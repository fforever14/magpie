package plugin

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func serveRegistry(t *testing.T, down *bool) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down != nil && *down {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		w.Write([]byte(testRegistry))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("MAGPIE_PLUGIN_MARKET", srv.URL)
	forgetMarket := func() { marketMu.Lock(); marketList, marketErr = nil, nil; marketMu.Unlock() }
	forgetMarket()
	t.Cleanup(forgetMarket)
	old := SubscriptionPlugin
	SubscriptionPlugin = func(id string) string {
		if id == "qoder-cn" {
			return "@magpie-community/opencode-qoder-auth"
		}
		return ""
	}
	t.Cleanup(func() { SubscriptionPlugin = old })
}

const testRegistry = `{"version":1,"plugins":[
{"package":"@magpie-community/opencode-workbuddy-auth","name":"WorkBuddy","providers":["workbuddy","workbuddy-ai"],"replaces":"workbuddy","community":true},
{"package":"@magpie-community/opencode-qoder-auth","name":"Qoder","providers":["qoder"],"replaces":"qoder","community":true},
{"package":"@magpie-community/opencode-commandcode-auth","name":"Command Code","providers":["commandcode-plan"],"replaces":"commandcode-plan","community":true},
{"package":"@magpie-community/opencode-zed-auth","name":"Zed","providers":["zed"],"replaces":"zed","community":true},
{"package":"@magpie-community/middleware-think-tags","name":"Think Tags","kind":"middleware","community":true},
{"package":"@magpie-community/opencode-twin-a-auth","name":"Twin A","providers":["twin"],"community":true},
{"package":"@magpie-community/opencode-twin-b-auth","name":"Twin B","providers":["twin"],"community":true}
]}`
