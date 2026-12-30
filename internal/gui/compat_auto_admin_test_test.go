package gui

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func adminDo(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	serveAdmin(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}
