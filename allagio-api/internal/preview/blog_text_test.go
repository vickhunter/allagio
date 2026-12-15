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

func TestBlogPreviewTextSkipsPostMetaParagraphs(t *testing.T) {
	const real = "The real opening paragraph explains what the article teaches."
	tests := []struct {
		name  string
		first string
		want  string
	}{
		{name: "plain date", first: "27 Nov 2026", want: real},
		{name: "italian date", first: "27 novembre 2026", want: real},
		{name: "italian abbreviated settembre", first: "27 set 2026", want: real},
		{name: "italian abbreviated giugno", first: "3 giu 2026", want: real},
		{name: "italian abbreviated dotted ottobre", first: "12 ott. 2026", want: real},
		{name: "italian published abbreviated date label", first: "Pubblicato il 1 dic 2026", want: real},
		{name: "month first date", first: "November 27, 2026", want: real},
		{name: "dotted abbreviated month first date", first: "Nov. 27, 2026", want: real},
		{name: "iso date", first: "2026-11-27", want: real},
		{name: "slash date", first: "27/11/2026", want: real},
		{name: "dotted date", first: "27.11.2026", want: real},
		{name: "published date label", first: "Pubblicato il 27 novembre 2026", want: real},
		{name: "updated date label", first: "Updated November 27, 2026", want: real},
		{name: "italian reading time", first: "15 min di lettura", want: real},
		{name: "english reading time", first: "5 min read", want: real},
		{name: "reading time label", first: "Lettura: 4 minuti", want: real},
		{name: "reversed reading time", first: "reading 5 minutes", want: real},
		{name: "italian byline", first: "di Victor Motricala", want: real},
		{name: "english byline", first: "By Jane Doe", want: real},
		{name: "written byline", first: "Scritto da Victor Motricala", want: real},
		{name: "english written byline", first: "Written by Jane Doe", want: real},
		{name: "posted byline", first: "posted by Jane Doe", want: real},
		{name: "author label byline", first: "Autore: Victor Motricala", want: real},
		{name: "english author label byline", first: "author: Jane Doe", want: real},
		{name: "date and reading time combination", first: "27 Nov 2026 · 15 min di lettura", want: real},
		{name: "comma separated combination", first: "November 27, 2026, 5 min read", want: real},
		{name: "hyphen separated combination", first: "27 Nov 2026 - 5 min read", want: real},
		{name: "byline and date combination", first: "By Jane Doe | 27 Nov 2026", want: real},
		{name: "unicode byline", first: "di Éloïse Dupont", want: real},
		{name: "uppercase date label", first: "AGGIORNATO IL 27 NOVEMBRE 2026", want: real},
		{name: "sentence containing a date", first: "Il 27 Nov 2026 abbiamo lanciato il quaderno.", want: "Il 27 Nov 2026 abbiamo lanciato il quaderno."},
		{name: "sentence containing minutes", first: "Bastano 15 minuti per configurarlo.", want: "Bastano 15 minuti per configurarlo."},
		{name: "sentence starting with by", first: "By the end of this post you will know how MCP works.", want: "By the end of this post you will know how MCP works."},
		{name: "sentence starting with set", first: "Set the notebook on the desk and start writing.", want: "Set the notebook on the desk and start writing."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := `<html><head><meta property="og:type" content="article"></head><body><article><p>` + tt.first + `</p><p>` + real + `</p></article></body></html>`
			if got := blogPreviewText(raw); got != tt.want {
				t.Fatalf("blogPreviewText() = %q, want %q", got, tt.want)
			}
		})
	}
}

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
