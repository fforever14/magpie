package provider

import (
	"net/http"
	"testing"
)

func revokedReq(t *testing.T, token string) *http.Request {
	t.Helper()
	req, _ := http.NewRequest("POST", "http://x", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}
