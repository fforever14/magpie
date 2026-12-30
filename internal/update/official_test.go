package update

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// The slim build never asks the official update hosts: the feed, GitHub's
// releases of it, the notes and the attestation are refused before a
// connection is made. A feed of the user's own (MAGPIE_UPDATE_FEED) works,
// which is what a self-hosted update server will be pointed at.

func TestOfficialFeedIsRefused(t *testing.T) {
	if !OfficialOff() {
		t.Fatal("OfficialOff is false: the official feed is reachable again?")
	}
	if _, err := Latest(context.Background()); !errors.Is(err, ErrOfficialOff) {
		t.Fatalf("Latest: %v", err)
	}
	if _, err := LatestEvery(context.Background(), "en"); !errors.Is(err, ErrOfficialOff) {
		t.Fatalf("LatestEvery: %v", err)
	}
	if _, err := LatestStable(context.Background()); !errors.Is(err, ErrOfficialOff) {
		t.Fatalf("LatestStable: %v", err)
	}
	if _, err := NotesBetween(context.Background(), "", "0.1.1", "en"); !errors.Is(err, ErrOfficialOff) {
		t.Fatalf("NotesBetween: %v", err)
	}
}

func TestOfficialHostsAreRefusedBeforeAConnection(t *testing.T) {
	asked := false
	trap := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		asked = true
		return nil, errors.New("reached the transport")
	})
	for _, u := range []string{
		Site + "/api/latest",
		Site + "/api/notes",
		"https://api.github.com/repos/yetone/magpie-releases/releases/latest",
		"https://github.com/yetone/magpie-releases/releases/download/v0.1.1/magpie-darwin.zip",
		"https://objects.githubusercontent.com/yetone/magpie-releases/file",
	} {
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, err = updateProxy{trap}.RoundTrip(req)
		if !errors.Is(err, ErrOfficialOff) {
			t.Errorf("%s: %v", u, err)
		}
	}
	if asked {
		t.Fatal("a request reached the transport: the refusal is not before the connection")
	}
	for _, u := range []string{
		"http://127.0.0.1:1/api/latest",
		"https://example.com/yetone/magpie-releases/releases/latest",
		"https://api.github.com/repos/someone-else/their-magpie/releases/latest",
	} {
		if official(u) {
			t.Errorf("%s counted as an official host", u)
		}
	}
}

// roundTripperFunc is a transport that says it was asked.
type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOwnFeedStillWorks(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	asked := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = true
		w.Write([]byte(`{"version":"9.9.9","url":"` + srvOwn(r) + `"}`))
	}))
	defer srv.Close()
	t.Setenv("MAGPIE_UPDATE_FEED", srv.URL)
	if _, err := Latest(context.Background()); err != nil {
		t.Fatalf("a feed of the user's own is refused too: %v", err)
	}
	if !asked {
		t.Fatal("the feed was not asked")
	}
}

// srvOwn is the httptest server's own address, for the handler above to
// name as the release page; a feed names where the release is.
func srvOwn(r *http.Request) string { return "http://" + r.Host }
