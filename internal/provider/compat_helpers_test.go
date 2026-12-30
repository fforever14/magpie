package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/yetone/magpie/internal/plugin"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func fakeJWT(claims map[string]any) string {
	b, _ := json.Marshal(claims)
	return "h." + base64.RawURLEncoding.EncodeToString(b) + ".sig"
}

func writeFile(t *testing.T, path string, v any) {
	t.Helper()
	b, _ := json.Marshal(v)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func signIn(t *testing.T) string {
	t.Helper()
	isolate(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows: os.UserHomeDir reads this, not HOME
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	exp := float64(time.Now().Add(time.Hour).Unix())
	writeFile(t, filepath.Join(home, ".codex", "auth.json"), map[string]any{
		"auth_mode": "chatgpt",
		"tokens": map[string]any{
			"id_token":      fakeJWT(map[string]any{"email": "me@example.com", "https://api.openai.com/auth": map[string]any{"chatgpt_plan_type": "pro", "chatgpt_account_id": "acct-1"}}),
			"access_token":  fakeJWT(map[string]any{"exp": exp}),
			"refresh_token": "r", "account_id": "acct-1",
		},
	})
	// Codex lists its models in its own cache; magpie reads that, nothing else.
	writeFile(t, filepath.Join(home, ".codex", "models_cache.json"), map[string]any{
		"models": []any{map[string]any{"slug": "gpt-5.5", "display_name": "GPT-5.5", "visibility": "list", "priority": 1}},
	})
	writeFile(t, filepath.Join(home, ".config", "github-copilot", "apps.json"), map[string]any{
		"github.com:Iv1.x": map[string]any{"user": "octocat", "oauth_token": "gho_x"},
	})
	return home
}

func isolate(t testing.TB) {
	t.Helper()
	// nor a read a test before it left running, though it isolated nothing
	endReadsOut(t, "before the test")
	// nor in the home every test shares, where one test's saved providers
	// are the next one's
	leaveSharedHome(t)
	oldKeychain, oldBase, oldExe := claudeKeychain, claudeBase, claudeExecutable
	oldDevin := DevinExecutable
	// a read this test leaves running ends with it (#3174): registered
	// first, this runs after every other cleanup, with the test's fakes
	// let go
	t.Cleanup(func() { endReadsOut(t, "after the test") })
	claudeKeychain = false
	claudeExecutable = func() string { return "" }
	// a Claude sign-in with no Claude Code downloads one: never in a test
	oldDownload := downloadClaudeCode
	downloadClaudeCode = func(context.Context) error { return errors.New("no Claude Code download in tests") }
	t.Cleanup(func() { downloadClaudeCode = oldDownload })
	// and a download a test started (FetchClaudeCode) ends with it
	t.Cleanup(endClaudeCodeFetch)
	// the machine's own devin, if it has one, is no test's
	DevinExecutable = func() string { return "" }
	// nor the login shell's Gemini key (agy's, import_agy.go)
	oldAgyEnv := agyLoginEnv
	agyLoginEnv = func(string) string { return "" }
	t.Cleanup(func() { agyLoginEnv = oldAgyEnv })
	// nor agy's keyring entry (#1908): a test switching agy's account
	// gets a stand-in of its own, never the system's
	oldAgyKeyring := agyKeyringHere
	agyKeyringHere = func() (agyKeyring, error) { return nil, errors.New("no system keyring in tests") }
	t.Cleanup(func() { agyKeyringHere = oldAgyKeyring })
	// nor a keychain read another test made, or what it read (#9846)
	endKeychainRuns(t)
	t.Cleanup(func() { endKeychainRuns(t) })
	forgetClaudeCredential()
	forgetClaudeStatus()
	devinStatus.forget()
	// nor Codex's keychain item (#2367): a test's has nothing in it,
	// whatever the system
	oldCodexKeychain, oldCodexHere := codexKeychain, codexKeychainHere
	codexKeychain = &fakeKeychain{}
	resetCodexKeychain()
	// a test's keychain answers at once: however loaded the machine, a
	// read isn't taken for one waiting on a prompt
	oldHold := keychainHold
	keychainHold = time.Minute
	// nor an account's allowance another test read, which LoginUsage and
	// the Usage page share
	loginUsageCache.Lock()
	loginUsageCache.m, loginUsageCache.pending = nil, nil
	loginUsageCache.Unlock()
	// nor what Copilot refused an account, or its sessions and picks: they
	// are kept by GitHub token, and every test signed in (signIn) has the
	// same one
	ForgetCopilotForTest()
	// nor the plans' and keys' cards: PlanQuotas and KeyBalances keep them
	// a minute, and CachedCards hands them on whatever their age
	forgetPlanQuotas()
	ForgetBalances()
	// nor when another test asked a saved account's list
	codexSavedAsked.Lock()
	codexSavedAsked.m = map[string]time.Time{}
	codexSavedAsked.Unlock()
	// nor which Codex sign-in another test's ChatGPT API account was found
	// to be (siwcTwin)
	forgetSIWCTwins()
	t.Cleanup(func() {
		claudeKeychain, claudeBase, claudeExecutable = oldKeychain, oldBase, oldExe
		DevinExecutable = oldDevin
		codexKeychain, codexKeychainHere = oldCodexKeychain, oldCodexHere
		keychainHold = oldHold
		resetCodexKeychain()
		forgetClaudeCredential()
		forgetClaudeStatus()
		devinStatus.forget()
	})
}

func endKeychainRuns(t testing.TB) {
	t.Helper()
	keychainRuns.Lock()
	runs := slices.Collect(maps.Values(keychainRuns.m))
	keychainRuns.Unlock()
	for _, r := range runs {
		select {
		case <-r.done:
		case <-time.After(time.Minute):
			t.Errorf("a keychain read still ran a minute on")
		}
	}
	keychainRuns.Lock()
	clear(keychainRuns.m)
	keychainRuns.Unlock()
	claudeCacheMu.Lock()
	claudeCacheC, claudeCacheLoc, claudeCacheOK = claudeCredentials{}, claudeCredentialLocation{}, false
	claudeCacheMu.Unlock()
	claudeKeychainUnread.Store(false)
}

func endReadsOut(t testing.TB, when string) {
	t.Helper()
	// a read gives up after 30s
	if n := ReadsOutEnded(time.Minute); n > 0 {
		t.Errorf("%d allowance or usage reads still ran a minute %s", n, when)
	}
}

func claudeSignIn(t *testing.T, home string, expiry time.Time) string {
	t.Helper()
	path := filepath.Join(home, ".claude", ".credentials.json")
	writeFile(t, path, map[string]any{
		"claudeAiOauth": map[string]any{
			"accessToken": "sk-ant-oat01-old", "refreshToken": "sk-ant-ort01-old",
			"expiresAt": expiry.UnixMilli(), "subscriptionType": "max",
			"scopes": []string{"user:inference", "user:profile"},
		},
		// what magpie must not clobber when it writes a refreshed token back
		"mcpOAuth": map[string]any{"plugin:slack:slack|x": map[string]any{"serverName": "Slack"}},
	})
	return path
}

func claudeHome(t *testing.T) string {
	t.Helper()
	isolate(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	// Windows finds the home in USERPROFILE
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	// a plugin host is this test's HOME's: one an earlier test left up
	// would answer a sign-out in that test's files, not these (#6761), so
	// none is up before, and the one this test starts ends with it
	stopPluginHost()
	t.Cleanup(stopPluginHost)
	forgetClaudeCredential()
	return home
}

func stopPluginHost() {
	if plugin.Running() {
		plugin.Restart()
	}
}
