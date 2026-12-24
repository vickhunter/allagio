package handlers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

var publicCopyBanned = regexp.MustCompile(`(?i)\bads?\b|fully automatic|\bpilots?\b|\brevolutionar(?:y|ies)\b|best-converting`)

func publicCopyHits(text string) []string {
	var hits []string
	for _, loc := range publicCopyBanned.FindAllStringIndex(text, -1) {
		word := text[loc[0]:loc[1]]
		before := ""
		if loc[0] > 0 {
			before = text[loc[0]-1 : loc[0]]
		}
		after := ""
		if loc[1] < len(text) {
			after = text[loc[1] : loc[1]+1]
		}
		starts := before == "" || strings.TrimSpace(before) == ""
		ends := after == "" || strings.TrimSpace(after) == "" || strings.ContainsAny(after, ".,;:!?")
		if !starts || !ends {
			continue
		}
		lineStart := strings.LastIndex(text[:loc[0]], "\n") + 1
		lineEnd := strings.Index(text[loc[1]:], "\n")
		if lineEnd < 0 {
			lineEnd = len(text)
		} else {
			lineEnd += loc[1]
		}
		if len(word) <= 3 && !strings.Contains(strings.TrimSpace(text[lineStart:lineEnd]), " ") {
			continue
		}
		hits = append(hits, word)
	}
	return hits
}

func addPublicCopyHits(t *testing.T, hits *[]string, where, text string) {
	t.Helper()
	for _, word := range publicCopyHits(text) {
		*hits = append(*hits, where+" contains "+word)
	}
}

func stripEmbeddedCode(text string) string {
	text = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`).ReplaceAllString(text, " ")
	text = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`).ReplaceAllString(text, " ")
	return regexp.MustCompile(`(?is)<[^>]+>`).ReplaceAllString(text, " ")
}

func proseStrings(src string) string {
	var b strings.Builder
	var quote byte
	for i := 0; i < len(src); i++ {
		c := src[i]
		if quote == 0 {
			if c == '"' || c == '\'' || c == '`' {
				quote = c
			}
			continue
		}
		if c == '\\' && i+1 < len(src) {
			b.WriteByte(' ')
			i++
			continue
		}
		if quote == '`' && c == '$' && i+1 < len(src) && src[i+1] == '{' {
			depth := 1
			i += 2
			for i < len(src) && depth > 0 {
				if src[i] == '{' {
					depth++
				} else if src[i] == '}' {
					depth--
				}
				i++
			}
			b.WriteByte(' ')
			i--
			continue
		}
		if c == quote {
			b.WriteByte('\n')
			quote = 0
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// publicCopyScannedExt is prose this test reads for banned words.
var publicCopyScannedExt = map[string]bool{
	".html": true, ".htm": true, ".js": true,
	".go": true, ".tsx": true, ".ts": true, ".mjs": true,
	".txt": true, ".css": true, ".php": true,
}

// publicCopyIgnoredExt is every other extension that already lives under
// ui/landing, affilio-api, or affilio-wp and is not the scanned prose:
// markdown docs, data, images, packages, and translations. An extension
// in neither map fails the scan. Renaming a text file to .page, or any
// new extension, cannot hide it.
var publicCopyIgnoredExt = map[string]bool{
	".json": true, ".jsonl": true, ".sql": true, ".yml": true, ".md": true,
	".mod": true, ".sum": true, ".po": true, ".mo": true,
	".png": true, ".svg": true, ".jpg": true, ".webp": true, ".ico": true, ".woff2": true,
	".pdf": true, ".webmanifest": true,
	".dist": true, ".example": true,
	".dockerignore": true,
}

// publicCopyIgnoredNames are extensionless build files, plus the coverage
// profile ci-test writes in this tree while the scan is running. Any other
// name, including another .out file, is unknown.
var publicCopyIgnoredNames = map[string]bool{
	"Dockerfile":   true,
	"Makefile":     true,
	"coverage.out": true,
}

const (
	publicCopyScan = iota
	publicCopyIgnore
	publicCopyUnknown
)

func publicCopyKind(name string) int {
	if publicCopyIgnoredNames[name] {
		return publicCopyIgnore
	}
	ext := filepath.Ext(name)
	if publicCopyScannedExt[ext] {
		return publicCopyScan
	}
	if publicCopyIgnoredExt[ext] {
		return publicCopyIgnore
	}
	return publicCopyUnknown
}

func walkPublicCopy(t *testing.T, root string, hits, unknown *[]string) {
	t.Helper()
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			if entry != nil && (entry.Name() == "node_modules" || entry.Name() == "dist" || entry.Name() == "fonts") {
				return filepath.SkipDir
			}
			return nil
		}
		name := entry.Name()
		switch publicCopyKind(name) {
		case publicCopyIgnore:
			return nil
		case publicCopyUnknown:
			*unknown = append(*unknown, path)
			return nil
		}
		if strings.HasSuffix(name, "_test.go") || strings.Contains(name, ".test.") || strings.HasSuffix(name, ".d.ts") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		ext := filepath.Ext(name)
		text := string(body)
		switch ext {
		case ".html", ".htm":
			text = stripEmbeddedCode(text)
		case ".js":
			text = proseStrings(text)
		}
		if ext == ".go" {
			var kept []string
			for _, line := range strings.Split(text, "\n") {
				cleaned := strings.ReplaceAll(line, `"/pilot"`, `""`)
				cleaned = strings.ReplaceAll(cleaned, "/pilot", "")
				kept = append(kept, cleaned)
			}
			text = strings.Join(kept, "\n")
		}
		addPublicCopyHits(t, hits, path, text)
		return nil
	})
}

func TestBannedCopyIncludesPlurals(t *testing.T) {
	for _, word := range []string{"ads", "pilots", "revolutionaries"} {
		if len(publicCopyHits("This line mentions "+word+".")) == 0 {
			t.Fatalf("plural %q was not banned", word)
		}
	}
	if len(publicCopyHits("This line mentions revolutionary.")) == 0 {
		t.Fatal("singular revolutionary was not banned")
	}
}

func TestPublicCopyUnknownExtensionFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.page"), []byte("a third-party page"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data.json"), []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "coverage.out"), []byte("mode: atomic"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.out"), []byte("ads"), 0o644); err != nil {
		t.Fatal(err)
	}
	var hits, unknown []string
	walkPublicCopy(t, dir, &hits, &unknown)
	if len(hits) != 0 {
		t.Fatalf("hits = %v", hits)
	}
	if len(unknown) != 2 {
		t.Fatalf("unknown = %v, want note.page and notes.out", unknown)
	}
	got := map[string]bool{}
	for _, path := range unknown {
		got[filepath.Base(path)] = true
	}
	if !got["note.page"] || !got["notes.out"] || got["coverage.out"] {
		t.Fatalf("unknown = %v, want note.page and notes.out", unknown)
	}
	if publicCopyKind("excerpt.txt") != publicCopyScan {
		t.Fatal("excerpt txt must be scanned")
	}
}

func TestSupportPage(t *testing.T) {
	r := gin.New()
	(&AgentEntry{}).Mount(r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/support", nil))
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("GET /support returned %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	for _, link := range []string{`href="https://github.com/vickhunter/allagio/issues"`, `href="/docs"`} {
		if !strings.Contains(rec.Body.String(), link) {
			t.Errorf("support page missing %s", link)
		}
	}
	if hits := publicCopyHits(stripEmbeddedCode(rec.Body.String())); len(hits) > 0 {
		t.Errorf("support page contains banned copy: %v", hits)
	}
}

func TestPublicPagesAvoidBannedCopy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var hits, unknown []string

	r := gin.New()
	(&HostedHandler{BaseURL: "http://127.0.0.1:8080"}).mountDemo(r.Group("/"))
	for _, path := range []string{"/demo", "/demo/start", "/demo/pricing", "/demo/docs", "/demo/privacy", "/demo/terms"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		addPublicCopyHits(t, &hits, path, stripEmbeddedCode(rec.Body.String()))
	}

	addPublicCopyHits(t, &hits, "llms.txt fallback", llmsBody())
	addPublicCopyHits(t, &hits, "llms-full.txt", llmsFullDocument())
	for _, name := range []string{"device-login.md", "settings.md", "listing-card.md", "modes.md", "account.md"} {
		body, ok := agentDoc(name)
		if !ok {
			t.Fatalf("missing %s", name)
		}
		addPublicCopyHits(t, &hits, name, body)
	}
	page := (&MerchantConnectionsHandler{BaseURL: "http://127.0.0.1:8080"}).connectionBody("Notebook", "product", "csrf", "")
	addPublicCopyHits(t, &hits, "stripe connect page", stripEmbeddedCode(string(page)))

	repo := filepath.Join("..", "..", "..")
	walkPublicCopy(t, filepath.Join(repo, "ui", "landing"), &hits, &unknown)
	walkPublicCopy(t, filepath.Join(repo, "affilio-api"), &hits, &unknown)
	walkPublicCopy(t, filepath.Join(repo, "affilio-wp"), &hits, &unknown)

	if len(unknown) > 0 {
		t.Errorf("public-copy scan does not know these files. An unknown extension fails the test, so renaming copy to a new extension cannot hide it:\n%s", strings.Join(unknown, "\n"))
	}
	if len(hits) > 0 {
		t.Errorf("public copy:\n%s", strings.Join(hits, "\n"))
	}
}
