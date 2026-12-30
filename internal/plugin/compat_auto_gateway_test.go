package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func gatewayFixture(t *testing.T, source string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"magpie":{"hooks":"./request.js"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "request.js"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func gatewayRequest(ctx context.Context, body []byte, info GatewayContext) []byte {
	run := GatewayBegin(ctx, body, info)
	if run == nil {
		return body
	}
	defer run.Close()
	return run.Body
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
