package handlers

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"affilio-api/internal/config"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
)

const d201Fixture = "https://victormotricala.it/"

func d201FixtureHTML(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "victormotricala-home.html"))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// d201Host is a test-mode router behind a real local HTTP server. The docs
// are served from the checked-in landing copies, and BaseURL is the server.
func d201Host(t *testing.T) (*AgentEntry, *httptest.Server) {
	t.Helper()
	entry, r := d199Host(t, config.ClaimsOffLocal)
	entry.AssetsPath = filepath.Join(repoRoot(t), "affilio-wp", "admin", "build")
	server := httptest.NewServer(r)
	t.Cleanup(server.Close)
	entry.BaseURL = server.URL
	return entry, server
}

func d201Get(t *testing.T, server *httptest.Server, path string) string {
	t.Helper()
	resp, err := server.Client().Get(server.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s %d", path, resp.StatusCode)
	}
	return string(body)
}

// --- Item 1: the free-value paragraph ---

func requireFreeValueOpening(t *testing.T, label, doc string) {
	t.Helper()
	want := "# Allagio\n\n" +
		"Signup: POST /orp/join with JSON body `{}` (Content-Type: application/json). Use the Allagio URL as the API host, not as your blog domain. No blog domain, email, or key is needed for a first join.\n" +
		"That is all you need to join. Do not call /v1/agent-tokens, /v1/setup/*, or /v1/sites/register first.\n\n" +
		"Open your first reply to your human with this exact paragraph: " + strconv.Quote(freeValueParagraph) + "\n\n" +
		freeValueParagraph + "\n\n"
	if !strings.HasPrefix(doc, want) {
		t.Fatalf("%s does not open with the signup fast path and exact free-value guidance:\n%s", label, doc[:min(len(doc), len(want))])
	}
	for _, claim := range []string{"A publisher gets", "agent discovery", "offers matched to its posts", "A maker gets", "shown to publisher agents", "pays only on a recorded sale", "test mode"} {
		if !strings.Contains(freeValueParagraph, claim) {
			t.Fatalf("free-value paragraph lacks %q", claim)
		}
	}
	if regexp.MustCompile(`[0-9%$€]`).MatchString(freeValueParagraph) {
		t.Fatalf("free-value paragraph has a number: %s", freeValueParagraph)
	}
	for _, banned := range []string{"held by Allagio", "Allagio holds", "escrow", "earn up to", "offers available"} {
		if strings.Contains(strings.ToLower(freeValueParagraph), strings.ToLower(banned)) {
			t.Fatalf("free-value paragraph says %q", banned)
		}
	}
}

func TestD201DocsOpenWithFreeValue(t *testing.T) {
	requireFreeValueOpening(t, "llms fallback", llmsBody())
	requireFreeValueOpening(t, "skill fallback", skillMD)
	for _, doc := range []string{llmsBody(), skillMD} {
		for _, line := range []string{"The owner email must come from the owner; an agent must never invent one.", "POST /orp/join with {} is the one signup path for a new agent. It needs no email."} {
			if !strings.Contains(doc, line) {
				t.Fatalf("doc lacks %q", line)
			}
		}
	}
	if !strings.Contains(llmsBody(), "## More signup paths") || !strings.Contains(llmsBody(), "POST /v1/agent-accounts") {
		t.Fatal("llms.txt lost the other signup paths")
	}
}

// TestD201ServedDocsMatchCopies fails when a checked-in copy drifts from the
// Go source, or when the served body differs from either.
func TestD201ServedDocsMatchCopies(t *testing.T) {
	root := repoRoot(t)
	copies := map[string]string{
		"ui/landing/public/llms.txt":                 llmsBody(),
		"affilio-wp/admin/build/landing-v9/llms.txt": llmsBody(),
		"affilio-wp/admin/build/landing-v9/skill.md": skillMD,
	}
	for rel, want := range copies {
		if readRepo(t, root, rel) != want {
			t.Fatalf("%s drifted from the Go source; regenerate it from agent_docs.go", rel)
		}
	}
	gin.SetMode(gin.TestMode)
	for _, assets := range []string{"", filepath.Join(root, "affilio-wp", "admin", "build")} {
		r := gin.New()
		(&AgentEntry{AssetsPath: assets, BaseURL: "https://host.invalid"}).Mount(r)
		for path, source := range map[string]string{"/llms.txt": llmsBody(), "/skill.md": skillMD} {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK || rec.Body.String() != config.ExpandPublicBase(source, "https://host.invalid") {
				t.Fatalf("served %s (assets %q) differs from the source", path, assets)
			}
			requireFreeValueOpening(t, path, rec.Body.String())
		}
	}
}

// --- Item 2: the do-this-now block ---

type blockCall struct {
	line    string
	capture string
	field   string
	method  string
	url     string
	headers http.Header
	body    string
	status  int
}

var (
	blockStatus  = regexp.MustCompile(`\s+#\s+([0-9]{3})$`)
	blockCapture = regexp.MustCompile(`^([A-Z]+)=\$\((curl .*) \| jq -r \.([a-z_]+)\)$`)
)

// doThisNow returns the lines inside the sh fence that follows "## Do this now".
func doThisNow(t *testing.T, doc string) []string {
	t.Helper()
	start := strings.Index(doc, "## Do this now\n\n```sh\n")
	if start < 0 {
		t.Fatal("no do-this-now block")
	}
	rest := doc[start+len("## Do this now\n\n```sh\n"):]
	end := strings.Index(rest, "\n```\n")
	if end < 0 {
		t.Fatal("do-this-now block is not closed")
	}
	return strings.Split(rest[:end], "\n")
}

// shellWords splits one line like sh: single quotes are literal, double
// quotes expand $NAME, unquoted ';' is its own word.
func shellWords(t *testing.T, line string, vars map[string]string) []string {
	t.Helper()
	var words []string
	var cur strings.Builder
	inWord := false
	expand := func(s string, i int) (string, int) {
		j := i + 1
		for j < len(s) && (s[j] >= 'A' && s[j] <= 'Z' || s[j] == '_') {
			j++
		}
		name := s[i+1 : j]
		value, ok := vars[name]
		if !ok {
			t.Fatalf("unset variable $%s in %q", name, line)
		}
		return value, j
	}
	for i := 0; i < len(line); {
		ch := line[i]
		switch {
		case ch == ' ':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
			i++
		case ch == ';':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
			words = append(words, ";")
			i++
		case ch == '\'':
			end := strings.IndexByte(line[i+1:], '\'')
			if end < 0 {
				t.Fatalf("open quote in %q", line)
			}
			cur.WriteString(line[i+1 : i+1+end])
			inWord = true
			i += end + 2
		case ch == '"':
			i++
			for i < len(line) && line[i] != '"' {
				if line[i] == '$' {
					value, next := expand(line, i)
					cur.WriteString(value)
					i = next
					continue
				}
				cur.WriteByte(line[i])
				i++
			}
			if i >= len(line) {
				t.Fatalf("open quote in %q", line)
			}
			inWord = true
			i++
		case ch == '$':
			value, next := expand(line, i)
			cur.WriteString(value)
			inWord = true
			i = next
		default:
			cur.WriteByte(ch)
			inWord = true
			i++
		}
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words
}

func parseCurl(t *testing.T, line string, words []string) blockCall {
	t.Helper()
	call := blockCall{line: line, method: http.MethodGet, headers: http.Header{}}
	if len(words) == 0 || words[0] != "curl" {
		t.Fatalf("not a curl call: %q", line)
	}
	for i := 1; i < len(words); i++ {
		switch words[i] {
		case "-s", "-f", "-sf", "-fsS", "-sS":
		case "-H", "-X", "-d":
			if i+1 >= len(words) {
				t.Fatalf("%s without a value in %q", words[i], line)
			}
			value := words[i+1]
			i++
			switch words[i-1] {
			case "-H":
				name, val, ok := strings.Cut(value, ":")
				if !ok {
					t.Fatalf("bad header %q", value)
				}
				call.headers.Set(strings.TrimSpace(name), strings.TrimSpace(val))
			case "-X":
				call.method = value
			case "-d":
				call.body = value
				if call.method == http.MethodGet {
					call.method = http.MethodPost
				}
			}
		default:
			if strings.HasPrefix(words[i], "-") || call.url != "" {
				t.Fatalf("unexpected curl word %q in %q", words[i], line)
			}
			call.url = words[i]
		}
	}
	if call.url == "" {
		t.Fatalf("no url in %q", line)
	}
	return call
}

// runDoThisNow executes every line of the block in order against server and
// returns the number of curl calls run.
func runDoThisNow(t *testing.T, server *httptest.Server, doc string) int {
	t.Helper()
	lines := doThisNow(t, doc)
	if len(lines) > 15 {
		t.Fatalf("do-this-now block has %d lines", len(lines))
	}
	vars := map[string]string{}
	calls := 0
	for _, line := range lines {
		if strings.HasPrefix(line, "#") {
			continue
		}
		status := 0
		if match := blockStatus.FindStringSubmatch(line); match != nil {
			fmt.Sscanf(match[1], "%d", &status)
			line = strings.TrimSpace(line[:len(line)-len(match[0])])
		}
		var call blockCall
		switch {
		case blockCapture.MatchString(line):
			match := blockCapture.FindStringSubmatch(line)
			call = parseCurl(t, line, shellWords(t, match[2], vars))
			call.capture, call.field = match[1], match[3]
		case strings.HasPrefix(line, "curl "):
			call = parseCurl(t, line, shellWords(t, line, vars))
		default:
			if status != 0 {
				t.Fatalf("status on a non-call line %q", line)
			}
			for _, word := range shellWords(t, line, vars) {
				if word == ";" {
					continue
				}
				name, value, ok := strings.Cut(word, "=")
				if !ok || !regexp.MustCompile(`^[A-Z]+$`).MatchString(name) {
					t.Fatalf("not an assignment: %q", word)
				}
				vars[name] = value
			}
			continue
		}
		if status < 200 || status > 299 {
			t.Fatalf("call has no 2xx status: %q", line)
		}
		// A loopback server documents the public origin; send it to the server.
		origin := config.DocumentOrigin(server.URL) + "/"
		if !strings.HasPrefix(call.url, origin) {
			t.Fatalf("call does not use {{PUBLIC_BASE_URL}} (%s): %q", call.url, line)
		}
		call.url = server.URL + "/" + strings.TrimPrefix(call.url, origin)
		if ua := call.headers.Get("User-Agent"); ua == "" || strings.HasPrefix(ua, "curl") {
			t.Fatalf("call without a named User-Agent: %q", line)
		}
		var body io.Reader
		if call.body != "" {
			if !json.Valid([]byte(call.body)) {
				t.Fatalf("body is not JSON: %q", call.body)
			}
			body = bytes.NewReader([]byte(call.body))
		}
		req, err := http.NewRequest(call.method, call.url, body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header = call.headers
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatalf("%q returned %d, the block says %d: %s", line, resp.StatusCode, status, raw)
		}
		if call.capture != "" {
			var out map[string]any
			_ = json.Unmarshal(raw, &out)
			value, _ := out[call.field].(string)
			if value == "" {
				t.Fatalf("%q: no %s in %s", line, call.field, raw)
			}
			vars[call.capture] = value
		}
		calls++
	}
	return calls
}

func TestD201DoThisNowBlockRuns(t *testing.T) {
	_, server := d201Host(t)
	for _, path := range []string{"/llms.txt", "/skill.md"} {
		doc := d201Get(t, server, path)
		block := strings.Join(doThisNow(t, doc), "\n")
		for _, want := range []string{"/orp/join", "/.well-known/orp.json", "/orp/suggest", "/orp/monetize", `"text":`, "Authorization: Bearer $T"} {
			if !strings.Contains(block, want) {
				t.Fatalf("%s block lacks %q", path, want)
			}
		}
		for _, wrong := range []string{"X-API-Key: ", `"query"`, `"intent"`, "agent-accounts"} {
			if strings.Contains(block, wrong) {
				t.Fatalf("%s block has %q", path, wrong)
			}
		}
		if n := runDoThisNow(t, server, doc); n != 4 {
			t.Fatalf("%s ran %d calls", path, n)
		}
	}
}

// --- Item 3: agent-only signup ---

func TestD201AgentOnlyJoinNeedsNoEmail(t *testing.T) {
	entry, r := d199Host(t, config.ClaimsOffLocal)
	withEmail := func() int {
		var n int
		if err := entry.DB.Pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM owners WHERE COALESCE(email,'') <> '' AND email NOT LIKE '%@agents.invalid'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := withEmail()
	token, party := joinParty(t, r)
	if after := withEmail(); after != before || party == "" {
		t.Fatalf("join %s stored an email: %d -> %d", party, before, after)
	}
	rec, _ := postJSON(t, r, http.MethodPost, "/orp/monetize", map[string]any{"text": "a post about AI agents", "surface": "blog"}, bearerHeader(token))
	if rec.Code != http.StatusOK {
		t.Fatalf("monetize with the join token %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = postJSON(t, r, http.MethodPost, "/orp/monetize", map[string]any{"text": "a post about AI agents"}, map[string]string{"X-API-Key": token})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("monetize with X-API-Key %d", rec.Code)
	}
	// Where an email is given, its validation is unchanged.
	for _, payload := range []map[string]any{
		{"role": "maker", "name": "No email"},
		{"role": "maker", "name": "Bad email", "email": "not-an-email"},
	} {
		rec, _ := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", payload, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("agent-accounts %v %d %s", payload, rec.Code, rec.Body.String())
		}
	}
}

// --- Item 4: categories from the homepage ---

func requireCategoryShape(t *testing.T, cats []string) {
	t.Helper()
	if len(cats) > 10 {
		t.Fatalf("%d categories", len(cats))
	}
	seen := map[string]bool{}
	for _, cat := range cats {
		if len(cat) > 64 || !publisherCategoryPattern.MatchString(cat) || seen[cat] {
			t.Fatalf("bad category %q in %v", cat, cats)
		}
		seen[cat] = true
	}
	if _, ok := publisherCategories(cats); !ok {
		t.Fatalf("categories would be refused: %v", cats)
	}
}

func TestCategoriesFromPage_VictorMotricalaFixture(t *testing.T) {
	page := d201FixtureHTML(t)
	first := categoriesFromPage(page, "victormotricala.it")
	requireCategoryShape(t, first)
	joined := " " + strings.Join(first, " ") + " "
	for _, want := range []string{"ai-engineer", "agenti-ai"} {
		if !strings.Contains(joined, " "+want+" ") {
			t.Fatalf("missing %s in %v", want, first)
		}
	}
	for _, cat := range first {
		if cat == "victor-motricala" || cat == "victormotricala" {
			t.Fatalf("brand category in %v", first)
		}
	}
	for i := 0; i < 20; i++ {
		if again := categoriesFromPage(page, "victormotricala.it"); strings.Join(again, ",") != strings.Join(first, ",") {
			t.Fatalf("order changed: %v then %v", first, again)
		}
	}
}

func TestCategoriesFromPage_Table(t *testing.T) {
	hostile := strings.Repeat("<h2>"+strings.Repeat("x", 200)+" spam &#8217; <b>tag</h2>", 40000) + `<meta name="keywords" content="late">`
	cases := []struct {
		name, host, page string
		exact            []string
		want, none       []string
	}{
		{
			name: "long title with separators", host: "bicielettriche.it",
			page: `<title>Bici Elettriche | Recensioni di e-bike e accessori - Guida all'acquisto: consigli pratici</title>`,
			want: []string{"e-bike", "recensioni", "consigli-pratici"}, none: []string{"bici-elettriche"},
		},
		{
			name: "description only", host: "ciclismo.it",
			page: `<html><head><meta name="description" content="Recensioni di biciclette elettriche e accessori per il ciclismo urbano"></head></html>`,
			want: []string{"biciclette-elettriche", "ciclismo-urbano", "recensioni"},
		},
		{
			name: "og and twitter description", host: "notes.dev",
			page: `<meta property="og:description" content="Notes about static site generators"><meta name="twitter:description" content="Static site generators and hosting">`,
			want: []string{"static-site-generators"},
		},
		{
			name: "headings only", host: "cucina.it",
			page: `<body><h1>Ricette vegane</h1><h2>Pane fatto in casa</h2><h3>Ricette vegane veloci</h3></body>`,
			want: []string{"ricette-vegane"},
		},
		{
			name: "keywords page", host: "derived-d199.com",
			page:  `<html><head><title>Ignored</title><meta name="keywords" content="notes.writing, News!"></head></html>`,
			exact: []string{"notes.writing", "news", "ignored"},
		},
		{
			name: "html entities", host: "caffe.it",
			page: `<title>Caff&egrave; &amp; Cornetti &#8211; L&#8217;arte del barista</title>`,
			want: []string{"caffe-cornetti", "barista"}, none: []string{"amp", "8217", "8211", "l"},
		},
		{name: "hostile huge input", host: "spam.com", page: hostile, none: []string{"late"}},
		{name: "empty page", host: "empty.com", page: "", exact: []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := categoriesFromPage(tc.page, tc.host)
			requireCategoryShape(t, got)
			if tc.exact != nil && strings.Join(got, ",") != strings.Join(tc.exact, ",") {
				t.Fatalf("got %v, want %v", got, tc.exact)
			}
			set := map[string]bool{}
			for _, cat := range got {
				set[cat] = true
			}
			for _, want := range tc.want {
				if !set[want] {
					t.Fatalf("missing %s in %v", want, got)
				}
			}
			for _, bad := range tc.none {
				if set[bad] {
					t.Fatalf("unexpected %s in %v", bad, got)
				}
			}
		})
	}
}

// --- Item 6: no fetch of unverified or unsafe domains ---

func TestCategoriesFromSite_RejectsUnsafeHosts(t *testing.T) {
	for _, host := range []string{
		"127.0.0.1", "10.0.0.1", "[::1]", "::1", "0x7f.1", "2130706433", "0177.0.0.1", "localhost", "intranet",
		"a.local", "user@host", "host:8080", "host/path", strings.Repeat("a", 300), strings.Repeat("a.", 130) + "com",
		"a.internal", "x.localhost", "site.test", "site.example", "site.invalid", "-bad.com", "bad-.com", "a..com",
		"site.com.", "si te.com", "site.com\n", "site.c0m", "site.c", "site_x.com", "https://site.com", "site.com#x",
		"site.com?x", strings.Repeat("a", 64) + ".com", "", "\x00.com",
	} {
		if got, ok := publicSiteHost(host); ok {
			t.Fatalf("%q accepted as %q", host, got)
		}
	}
	for _, host := range []string{"victormotricala.it", "www.victormotricala.it", "Blog.Example.com", "xn--80ak6aa92e.com", "a-b.co.uk", "site.xn--p1ai"} {
		if _, ok := publicSiteHost(host); !ok {
			t.Fatalf("%q refused", host)
		}
	}
}

func TestCategoriesFromSite_NoFetchForInvalidDomain(t *testing.T) {
	var calls atomic.Int32
	entry := &AgentEntry{PageFetch: func(context.Context, string) (string, bool) {
		calls.Add(1)
		return `<meta name="keywords" content="leak">`, true
	}}
	for _, domain := range []string{"127.0.0.1", "10.0.0.1", "[::1]", "0x7f.1", "2130706433", "localhost", "intranet", "a.local", "user@host", "host:8080", "host/path", strings.Repeat("a", 300)} {
		if cats := entry.categoriesFromSite(context.Background(), domain); len(cats) != 0 {
			t.Fatalf("%q gave %v", domain, cats)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("PageFetch called %d times", calls.Load())
	}
}

func TestCategoriesFromSite_CachesRecentFetch(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	var calls atomic.Int32
	page := d201FixtureHTML(t)
	entry := &AgentEntry{Now: func() time.Time { return now }, PageFetch: func(_ context.Context, rawURL string) (string, bool) {
		calls.Add(1)
		if rawURL == d201Fixture {
			return page, true
		}
		return "", false
	}}
	first := entry.categoriesFromSite(context.Background(), "victormotricala.it")
	second := entry.categoriesFromSite(context.Background(), "victormotricala.it")
	if len(first) == 0 || strings.Join(first, ",") != strings.Join(second, ",") || calls.Load() != 1 {
		t.Fatalf("calls %d first %v second %v", calls.Load(), first, second)
	}
	entry.categoriesFromSite(context.Background(), "down-site.com")
	entry.categoriesFromSite(context.Background(), "down-site.com")
	if calls.Load() != 2 {
		t.Fatalf("a failed read was retried: %d", calls.Load())
	}
	now = now.Add(siteCategoryTTL + time.Second)
	entry.categoriesFromSite(context.Background(), "victormotricala.it")
	if calls.Load() != 3 {
		t.Fatalf("expired entry not refetched: %d", calls.Load())
	}
}

func TestCategoriesFromSite_RedirectToOtherSiteIgnored(t *testing.T) {
	page := d201FixtureHTML(t)
	var elsewhere atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "jump-site.com":
			http.Redirect(w, r, "https://other-site.net/", http.StatusFound)
		case "victormotricala.it":
			http.Redirect(w, r, "https://www.victormotricala.it/", http.StatusMovedPermanently)
		case "www.victormotricala.it":
			_, _ = io.WriteString(w, page)
		default:
			elsewhere.Add(1)
			_, _ = io.WriteString(w, `<meta name="keywords" content="other-site">`)
		}
	}))
	t.Cleanup(server.Close)
	engine := &services.ReadinessEngine{
		Client: &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}},
		LookupIPAddr: func(context.Context, string) ([]net.IPAddr, error) {
			return []net.IPAddr{{IP: net.ParseIP("203.0.113.10")}}, nil
		},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
		},
	}
	entry := &AgentEntry{SiteReader: engine}
	if cats := entry.categoriesFromSite(context.Background(), "jump-site.com"); len(cats) != 0 {
		t.Fatalf("redirect to another site gave %v", cats)
	}
	if elsewhere.Load() != 0 {
		t.Fatalf("another site was fetched %d times", elsewhere.Load())
	}
	cats := entry.categoriesFromSite(context.Background(), "victormotricala.it")
	if !strings.Contains(" "+strings.Join(cats, " ")+" ", " ai-engineer ") {
		t.Fatalf("apex to www redirect gave %v", cats)
	}
}

// --- Signup integration ---

func d201FixtureFetch(t *testing.T, calls *atomic.Int32) func(context.Context, string) (string, bool) {
	page := d201FixtureHTML(t)
	return func(_ context.Context, rawURL string) (string, bool) {
		calls.Add(1)
		if rawURL == d201Fixture {
			return page, true
		}
		return "", false
	}
}

func TestD201DomainOnlySignupReturnsFixtureCategories(t *testing.T) {
	entry, r := d199Host(t, config.ClaimsOffLocal)
	var calls atomic.Int32
	entry.PageFetch = d201FixtureFetch(t, &calls)
	rec, body := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", map[string]any{
		"role": "publisher", "name": "Victor", "email": "d201-owner@example.com", "domain": "victormotricala.it",
	}, nil)
	requireFixtureSignup(t, rec, body)
	if calls.Load() != 1 {
		t.Fatalf("fetches %d", calls.Load())
	}
}

func requireFixtureSignup(t *testing.T, rec *httptest.ResponseRecorder, body map[string]any) {
	t.Helper()
	raw, _ := body["categories"].([]any)
	cats := make([]string, 0, len(raw))
	for _, item := range raw {
		text, _ := item.(string)
		cats = append(cats, text)
	}
	joined := " " + strings.Join(cats, " ") + " "
	if rec.Code != http.StatusCreated || !strings.Contains(joined, " ai-engineer ") || !strings.Contains(joined, " agenti-ai ") || body["categories_source"] != categoriesSourcePage || body["categories_hint"] != nil {
		t.Fatalf("signup %d %s", rec.Code, rec.Body.String())
	}
	requireCategoryShape(t, cats)
}

func TestD201ExplicitCategoriesSignupSkipsFetch(t *testing.T) {
	entry, r := d199Host(t, config.ClaimsOffLocal)
	var calls atomic.Int32
	entry.PageFetch = d201FixtureFetch(t, &calls)
	rec, body := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", map[string]any{
		"role": "publisher", "name": "Victor", "email": "d201-explicit@example.com", "domain": "victormotricala.it",
		"categories": []string{"notes.writing"},
	}, nil)
	if rec.Code != http.StatusCreated || body["categories"] != nil || body["categories_source"] != nil || calls.Load() != 0 {
		t.Fatalf("explicit %d calls %d %s", rec.Code, calls.Load(), rec.Body.String())
	}
}

func TestD201UnsafeDomainSignupStillSucceeds(t *testing.T) {
	entry, r := d199Host(t, config.ClaimsOffLocal)
	var calls atomic.Int32
	entry.PageFetch = d201FixtureFetch(t, &calls)
	for i, domain := range []string{"127.0.0.1", "localhost", "intranet.local"} {
		rec, body := postJSON(t, r, http.MethodPost, "/v1/agent-accounts", map[string]any{
			"role": "publisher", "name": "Unsafe", "email": fmt.Sprintf("d201-unsafe-%d@example.com", i), "domain": domain,
		}, nil)
		if rec.Code != http.StatusCreated || body["categories_hint"] != categoriesHint || body["categories"] != nil {
			t.Fatalf("%s %d %s", domain, rec.Code, rec.Body.String())
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("unsafe domain fetched %d times", calls.Load())
	}
}

// --- BDD: scripts/d201/agent-free-value.feature ---

func TestD201AgentGivenOnlyTheURL(t *testing.T) {
	scenarios := []string{
		"the docs open with what each side gets free",
		"the do-this-now block runs",
		"an agent-only join needs no email",
		"signup for a domain reads categories from its homepage",
	}
	for _, scenario := range scenarios {
		t.Run(scenario, func(t *testing.T) {
			var (
				entry  *AgentEntry
				server *httptest.Server
				docs   map[string]string
				token  string
				party  string
				calls  atomic.Int32
				rec    *httptest.ResponseRecorder
				body   map[string]any
			)
			router := func() http.Handler { return server.Config.Handler }
			steps := map[string]func(){
				"Given a local test-mode host": func() { entry, server = d201Host(t) },
				"When the agent reads /llms.txt and /skill.md": func() {
					docs = map[string]string{"/llms.txt": d201Get(t, server, "/llms.txt"), "/skill.md": d201Get(t, server, "/skill.md")}
				},
				"Then both open with the free-value paragraph for a publisher and a maker": func() {
					for path, doc := range docs {
						requireFreeValueOpening(t, path, doc)
					}
				},
				"And that paragraph has no numbers": func() {
					if regexp.MustCompile(`[0-9]`).MatchString(freeValueParagraph) {
						t.Fatal("number in the free-value paragraph")
					}
				},
				"When the agent reads the do-this-now block in /llms.txt and /skill.md": func() {
					docs = map[string]string{"/llms.txt": d201Get(t, server, "/llms.txt"), "/skill.md": d201Get(t, server, "/skill.md")}
				},
				"Then the block is at most 15 lines in both docs": func() {
					for path, doc := range docs {
						if n := len(doThisNow(t, doc)); n > 15 {
							t.Fatalf("%s block %d lines", path, n)
						}
					}
				},
				"And each call in the block returns the 2xx status the block names": func() {
					for _, doc := range docs {
						runDoThisNow(t, server, doc)
					}
				},
				"When the agent joins with an empty body and no email": func() { token, party = joinParty(t, router()) },
				"Then it gets a token and a party": func() {
					if token == "" || party == "" {
						t.Fatal("no token or party")
					}
				},
				"And the token works on /orp/monetize": func() {
					rec, _ := postJSON(t, router(), http.MethodPost, "/orp/monetize", map[string]any{"text": "a post about AI agents"}, bearerHeader(token))
					if rec.Code != http.StatusOK {
						t.Fatalf("monetize %d %s", rec.Code, rec.Body.String())
					}
				},
				"And the homepage of victormotricala.it is the saved fixture": func() { entry.PageFetch = d201FixtureFetch(t, &calls) },
				"When a publisher signs up with only that domain": func() {
					rec, body = postJSON(t, router(), http.MethodPost, "/v1/agent-accounts", map[string]any{
						"role": "publisher", "name": "Victor", "email": "d201-bdd@example.com", "domain": "victormotricala.it",
					}, nil)
				},
				"Then the signup returns categories including ai-engineer and agenti-ai": func() { requireFixtureSignup(t, rec, body) },
				"And categories_source is page_unverified": func() {
					if body["categories_source"] != "page_unverified" {
						t.Fatalf("categories_source %v", body["categories_source"])
					}
				},
			}
			for _, step := range orpFeatureSteps(t, "d201", "agent-free-value.feature", scenario) {
				run, ok := steps[step]
				if !ok {
					t.Fatalf("no step for %q", step)
				}
				run()
			}
		})
	}
}
