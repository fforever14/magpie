package provider

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func claudeAuthFixture(t *testing.T, lapse string) (Provider, savedLogin) {
	t.Helper()
	testHome := claudeHome(t)
	noAnthropic(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	claudeSignIn(t, testHome, time.Now().Add(time.Hour))
	writeFile(t, filepath.Join(testHome, ".claude.json"), map[string]any{
		"oauthAccount": map[string]any{"emailAddress": "own@example.com"},
	})
	side := savedLogin{Agent: "claude", User: "side@example.com", On: true, Plan: "max", Seen: time.Now().Add(-time.Hour), Lapsed: lapse,
		Auth: mustJSONRaw(t, map[string]any{"claudeAiOauth": map[string]any{
			"accessToken": "old-access", "refreshToken": "old-refresh",
			"expiresAt": time.Now().Add(time.Hour).UnixMilli(), "subscriptionType": "max",
		}})}
	writeFile(t, loginsPath(), []savedLogin{side})
	forgetAccountCaches()
	p, ok := find(All(), "claude")
	if !ok {
		t.Fatal("own Claude account missing")
	}
	if p.Account.User != "own@example.com" || p.Account.Unnamed() {
		t.Fatalf("own account named by its profile: %q unnamed %v", p.Account.User, p.Account.Unnamed())
	}
	return p, side
}

func claudeLapseOf(user string) string {
	for _, l := range Logins("claude") {
		if strings.EqualFold(l.User, user) {
			return l.Lapsed
		}
	}
	return ""
}

func sideToken(t *testing.T, p Provider, user string) (string, error) {
	t.Helper()
	for _, q := range p.AlsoOn() {
		if q.Account.User == user {
			dir, _, err := q.Account.Token(context.Background())
			return dir, err
		}
	}
	t.Fatalf("%s is not among the accounts on", user)
	return "", nil
}
