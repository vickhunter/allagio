package preview

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestBlogPreviewUsesTheDescription(t *testing.T) {
	post, err := os.ReadFile("testdata/connettori-plugin-claude.html")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := os.ReadFile("testdata/blog_no_description.html")
	if err != nil {
		t.Fatal(err)
	}
	long := `<html><head><meta property="og:type" content="article"><meta property="og:description" content="` + strings.TrimSpace(strings.Repeat("alpha ", 80)) + `"></head><body><p>Unused body.</p></body></html>`
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/ai/connettori-plugin-claude":
			_, _ = w.Write(post)
		case "/notes/plain":
			_, _ = w.Write(plain)
		case "/notes/long":
			_, _ = io.WriteString(w, long)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(page.Close)
	f := Fetcher{
		LookupIP:    func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("203.0.113.10")}, nil },
		DialContext: dialPage(page, new([]string)),
	}

	got, err := f.Fetch(context.Background(), "http://preview.example/ai/connettori-plugin-claude")
	if err != nil {
		t.Fatal(err)
	}
	const want = "I connettori di Claude collegano Drive, Gmail, Canva e HubSpot via MCP. Quali attivare nel marketing, come installare i plugin e cosa include il piano Free."
	if got.Channel != "blog" || got.Text != want {
		t.Fatalf("channel %s text %q", got.Channel, got.Text)
	}
	for _, clutter := range []string{"Indice", "Condividi", "0%", "min di lettura", "Victor Motricala"} {
		if strings.Contains(got.Text, clutter) {
			t.Fatalf("text contains %q: %q", clutter, got.Text)
		}
	}

	fallback, err := f.Fetch(context.Background(), "http://preview.example/notes/plain")
	if err != nil {
		t.Fatal(err)
	}
	const first = "A pocket notebook for daily pages is the first real paragraph of this article and it should be the preview."
	if fallback.Channel != "blog" || fallback.Text != first {
		t.Fatalf("fallback channel %s text %q", fallback.Channel, fallback.Text)
	}
	for _, clutter := range []string{"Indice", "Condividi", "0%", "min di lettura", "Victor Motricala", "second paragraph"} {
		if strings.Contains(fallback.Text, clutter) {
			t.Fatalf("fallback contains %q: %q", clutter, fallback.Text)
		}
	}

	capped, err := f.Fetch(context.Background(), "http://preview.example/notes/long")
	if err != nil {
		t.Fatal(err)
	}
	if capped.Channel != "blog" || len([]rune(capped.Text)) > 280 || !strings.HasPrefix(strings.TrimSpace(strings.Repeat("alpha ", 80)), capped.Text) {
		t.Fatalf("capped %q (%d)", capped.Text, len([]rune(capped.Text)))
	}
	if strings.HasSuffix(capped.Text, "alph") {
		t.Fatalf("cut a word: %q", capped.Text)
	}
}
