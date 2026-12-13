package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

func homeDiscoveryRouter(t *testing.T, baseURL string) (*HostedHandler, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := &HostedHandler{
		BaseURL:       baseURL,
		AssetsPath:    filepath.Join(repoRoot(t), "affilio-wp", "admin", "build"),
		DownloadsPath: t.TempDir(),
	}
	router := gin.New()
	h.Mount(router)
	(&AgentEntry{AssetsPath: h.AssetsPath, BaseURL: h.BaseURL}).Mount(router)
	return h, router
}

func homeDiscoveryRequest(router http.Handler, method, path string, accept ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for _, value := range accept {
		req.Header.Add("Accept", value)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestHomeHTMLDiscoveryOnlyAddsHints(t *testing.T) {
	const base = "https://allagio.example"
	h, router := homeDiscoveryRouter(t, base+"/")
	file := filepath.Join(h.AssetsPath, "home.html")
	built, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	rec := homeDiscoveryRequest(router, http.MethodGet, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /: %d", rec.Code)
	}
	response := rec.Body.String()
	head := htmlSection(t, response, "<head>", "</head>")
	body := htmlSection(t, response, "<body>", "</body>")
	noscript := htmlSection(t, body, "<noscript>", "</noscript>")
	alternate := `<link rel="alternate" type="text/markdown" href="` + base + `/llms.txt">`
	if !strings.Contains(head, alternate) || !strings.Contains(head, `<meta name="agents" content="Read /llms.txt first, then /skill.md. Free to join in test mode.">`) {
		t.Fatal("missing head discovery tags")
	}
	for _, want := range []string{
		"<p>" + freeValueParagraph + "</p>",
		`<a href="` + base + `/llms.txt">/llms.txt</a>`,
		`<a href="` + base + `/skill.md">/skill.md</a>`,
	} {
		if !strings.Contains(noscript, want) {
			t.Fatalf("noscript missing %q", want)
		}
	}
	strip := regexp.MustCompile(`(?s)    <link rel="alternate" type="text/markdown"[^>]*>\n    <meta name="agents"[^>]*>\n|\n    <noscript>.*?</noscript>`)
	renderedBuilt, err := executeLandingTemplate("home.html", built, h.landingView())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(strip.ReplaceAll(rec.Body.Bytes(), nil), renderedBuilt) {
		t.Fatal("home response changed beyond the injected hints")
	}
	after, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(after, built) {
		t.Fatalf("built home file changed; read error: %v", err)
	}
	for _, path := range []string{"/makers", "/publishers", "/protocol", "/you"} {
		other := homeDiscoveryRequest(router, http.MethodGet, path)
		if other.Code != http.StatusOK || strings.Contains(other.Body.String(), `name="agents"`) ||
			strings.Contains(other.Body.String(), alternate) || strings.Contains(other.Body.String(), freeValueParagraph) ||
			other.Header().Get("Link") != "" {
			t.Fatalf("%s: status %d or unexpected home hints", path, other.Code)
		}
	}
}

func htmlSection(t *testing.T, source, open, close string) string {
	t.Helper()
	_, content, found := strings.Cut(source, open)
	if found {
		if section, _, closed := strings.Cut(content, close); closed {
			return section
		}
	}
	t.Fatalf("missing %s ... %s", open, close)
	return ""
}

func TestHomeDiscoveryPreservesShellTagsAndFile(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, headEnd, bodyStart string
	}{
		{"body class", "</head>", `<body class="x">`},
		{"quoted delimiter", "</head>", `<body class="x > y">`},
		{"uppercase tags", "</HEAD \t>", "<BODY\n lang=\"en\">"},
		{"missing body", "</head>", ""},
		{"missing head close", "", `<body lang="en">`},
		{"missing both", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "home.html")
			built := `<!doctype html><html><head><!-- </head><body> --><script>let s = "</head><body>";</script>` +
				tc.headEnd + tc.bodyStart + `<div id="root"></div></html>`
			if err := os.WriteFile(file, []byte(built), 0o644); err != nil {
				t.Fatal(err)
			}
			router := gin.New()
			h := &HostedHandler{AssetsPath: dir}
			h.Mount(router)
			rendered, err := executeLandingTemplate("home.html", []byte(built), h.landingView())
			if err != nil {
				t.Fatal(err)
			}
			rec := homeDiscoveryRequest(router, http.MethodGet, "/")
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /: %d", rec.Code)
			}
			got := rec.Body.String()
			head := regexp.MustCompile(`(?s)  <link rel="alternate" type="text/markdown"[^>]*>\n    <meta name="agents"[^>]*>\n  `)
			noscript := regexp.MustCompile(`(?s)\n    <noscript>.*?</noscript>`)
			headHints := head.FindString(got)
			if tc.headEnd == "" && headHints != "" ||
				tc.headEnd != "" && (headHints == "" || !strings.Contains(got, headHints+tc.headEnd)) {
				t.Fatal("head hints must precede the real closing head tag only")
			}
			if tc.bodyStart == "" && noscript.MatchString(got) ||
				tc.bodyStart != "" && !strings.Contains(got, tc.bodyStart+"\n    <noscript>") {
				t.Fatal("noscript must follow the real opening body tag only")
			}
			if stripped := noscript.ReplaceAllString(head.ReplaceAllString(got, ""), ""); stripped != string(rendered) {
				t.Fatal("home response changed beyond the injected hints")
			}
			if after, err := os.ReadFile(file); err != nil || string(after) != built {
				t.Fatalf("built home file changed; read error: %v", err)
			}
		})
	}
}

func TestHomeDiscoveryNegotiatesMarkdown(t *testing.T) {
	_, router := homeDiscoveryRouter(t, "https://allagio.example")
	llms := homeDiscoveryRequest(router, http.MethodGet, "/llms.txt")
	if llms.Code != http.StatusOK {
		t.Fatalf("GET /llms.txt: %d", llms.Code)
	}
	requireFreeValueOpening(t, "/llms.txt", llms.Body.String())
	home := homeDiscoveryRequest(router, http.MethodGet, "/")
	for _, tc := range []struct {
		name     string
		accept   []string
		markdown bool
	}{
		{"default", nil, false},
		{"wildcard", []string{"*/*"}, false},
		{"browser", []string{"text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"}, false},
		{"html", []string{"text/html"}, false},
		{"markdown", []string{"text/markdown"}, true},
		{"markdown preferred", []string{"text/html;q=0.5", "text/markdown;q=0.9"}, true},
		{"tied", []string{"text/markdown,text/html"}, false},
		{"html preferred", []string{"text/markdown;q=0.2,text/html;q=0.8"}, false},
		{"markdown excluded", []string{"text/markdown;q=0,*/*"}, false},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			t.Run(tc.name+"/"+method, func(t *testing.T) {
				rec := homeDiscoveryRequest(router, method, "/", tc.accept...)
				if rec.Code != http.StatusOK || rec.Header().Get("Vary") != "Accept" ||
					rec.Header().Get("Link") != `</llms.txt>; rel="alternate"; type="text/markdown"` ||
					rec.Header().Get("Cache-Control") != "no-store" {
					t.Fatalf("status %d headers %v", rec.Code, rec.Header())
				}
				wantType, wantBody := "text/html; charset=utf-8", home.Body.String()
				if tc.markdown {
					wantType, wantBody = "text/markdown; charset=utf-8", llms.Body.String()
				}
				if method == http.MethodHead {
					wantBody = ""
				}
				if rec.Header().Get("Content-Type") != wantType || rec.Body.String() != wantBody {
					t.Fatalf("wrong representation (type %q, body length %d)", rec.Header().Get("Content-Type"), rec.Body.Len())
				}
			})
		}
	}
}

func TestD201AgentFindsDocsFromHome(t *testing.T) {
	var server *httptest.Server
	var home string
	var docs map[string]string
	steps := map[string]func(){
		"Given a local test-mode host": func() {
			_, router := homeDiscoveryRouter(t, "http://127.0.0.1")
			server = httptest.NewServer(router)
			t.Cleanup(server.Close)
		},
		"When the agent fetches only the given URL as HTML": func() {
			home = d201Get(t, server, "/")
		},
		"Then the HTML exposes the free-value paragraph without JavaScript": func() {
			body := htmlSection(t, home, "<body>", "</body>")
			if !strings.Contains(htmlSection(t, body, "<noscript>", "</noscript>"), freeValueParagraph) {
				t.Fatal("home noscript has no free-value paragraph")
			}
		},
		"And the agent finds and follows both docs links from the response": func() {
			doc, err := html.ParseWithOptions(strings.NewReader(home), html.ParseOptionEnableScripting(false))
			if err != nil {
				t.Fatal(err)
			}
			docs = make(map[string]string)
			for node := range doc.Descendants() {
				attrs := make(map[string]string, len(node.Attr))
				for _, attr := range node.Attr {
					attrs[attr.Key] = attr.Val
				}
				if !(node.Data == "link" && attrs["rel"] == "alternate" && attrs["type"] == "text/markdown") &&
					!(node.Data == "a" && node.Parent.Parent.Data == "noscript") {
					continue
				}
				ref, err := url.Parse(attrs["href"])
				if err != nil || ref.IsAbs() || ref.Host != "" {
					t.Fatalf("unexpected off-host discovery link %q", attrs["href"])
				}
				if ref.Path == "/llms.txt" || ref.Path == "/skill.md" {
					docs[ref.Path] = d201Get(t, server, ref.RequestURI())
				}
			}
			if len(docs) != 2 {
				t.Fatalf("read %d docs, want both", len(docs))
			}
		},
		"And both docs open with the same free-value paragraph": func() {
			for path, doc := range docs {
				requireFreeValueOpening(t, path, doc)
			}
		},
	}
	for _, step := range orpFeatureSteps(t, "d201", "agent-discovery.feature", "agent given only the URL finds the docs from /") {
		run, ok := steps[step]
		if !ok {
			t.Fatalf("no step for %q", step)
		}
		run()
	}
}
