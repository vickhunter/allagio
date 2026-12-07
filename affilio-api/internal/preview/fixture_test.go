package preview

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestFixtureOriginFetchesLoopbackAndBlocksEverythingElse(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<html><head><title>Launch load fixture</title></head><body><p>A local page for the launch load run.</p></body></html>`)
	}))
	t.Cleanup(page.Close)
	origin, err := url.Parse(page.URL)
	if err != nil {
		t.Fatal(err)
	}
	fetcher := Fetcher{
		FixtureOrigin: origin,
		FixtureOnly:   true,
		LookupIP: func(context.Context, string) ([]net.IP, error) {
			t.Fatal("a fixture fetch must not resolve a name")
			return nil, nil
		},
	}
	got, err := fetcher.Fetch(context.Background(), page.URL+"/p/1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Launch load fixture" || got.Text == "" {
		t.Fatalf("page = %+v", got)
	}
	if _, err = fetcher.Fetch(context.Background(), page.URL+"/p/2"); err != nil {
		t.Fatal(err)
	}
	if _, err = fetcher.Fetch(context.Background(), "https://example.com/launch-load"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("public url: %v", err)
	}
	other := *origin
	other.Host = net.JoinHostPort(origin.Hostname(), "9")
	if _, err = fetcher.Fetch(context.Background(), other.String()+"/p/1"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("other port: %v", err)
	}
	if _, err = fetcher.Fetch(context.Background(), "http://127.0.0.1/p/1"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("port 80: %v", err)
	}
}
