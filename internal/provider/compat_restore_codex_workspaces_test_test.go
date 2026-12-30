package provider

import (
	"encoding/json"
	"testing"
)

func workspaceOf(t *testing.T, user string) (workspace, refresh string) {
	t.Helper()
	for _, l := range readLogins() {
		if l.Agent == "codex" && l.User == user {
			var a codexAuth
			json.Unmarshal(l.Auth, &a)
			return a.Tokens.AccountID, a.Tokens.RefreshToken
		}
	}
	t.Fatalf("%q isn't saved: %+v", user, readLogins())
	return "", ""
}
