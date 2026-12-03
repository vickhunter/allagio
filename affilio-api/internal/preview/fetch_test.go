package preview

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
)

func TestGuardBlocksEachRange(t *testing.T) {
	blocked := []struct {
		name string
		ip   string
	}{
		{"loopback v4", "127.0.0.1"},
		{"loopback v4 upper", "127.255.255.255"},
		{"loopback v6", "::1"},
		{"private 10", "10.0.0.1"},
		{"private 10 upper", "10.255.255.255"},
		{"private 172.16", "172.16.0.1"},
		{"private 172.31", "172.31.255.255"},
		{"private 192.168", "192.168.1.1"},
		{"unique local fc00", "fc00::1"},
		{"unique local fd00", "fd00::1"},
		{"link-local v4", "169.254.169.254"},
		{"link-local v4 low", "169.254.0.1"},
		{"link-local v6", "fe80::1"},
		{"cgnat low", "100.64.0.1"},
		{"cgnat high", "100.127.255.254"},
		{"multicast v4", "224.0.0.1"},
		{"multicast v4 high", "239.255.255.255"},
		{"multicast v6", "ff00::1"},
		{"link-local multicast v6", "ff02::1"},
		{"unspecified v4", "0.0.0.0"},
		{"unspecified v6", "::"},
		{"this-network v4", "0.1.2.3"},
		{"this-network v4 high", "0.255.255.255"},
		{"ietf protocol assignments", "192.0.0.170"},
		{"benchmarking", "198.18.0.1"},
		{"benchmarking high", "198.19.255.255"},
		{"reserved v4", "240.0.0.1"},
		{"broadcast", "255.255.255.255"},
		{"ipv4-mapped this-network", "::ffff:0.10.0.1"},
		{"ipv4-mapped broadcast", "::ffff:255.255.255.255"},
		{"ipv4-mapped loopback", "::ffff:127.0.0.1"},
		{"ipv4-mapped private", "::ffff:10.1.2.3"},
		{"ipv4-mapped 172.16", "::ffff:172.16.5.5"},
		{"ipv4-mapped 192.168", "::ffff:192.168.0.1"},
		{"ipv4-mapped link-local", "::ffff:169.254.169.254"},
		{"ipv4-mapped cgnat", "::ffff:100.64.1.1"},
		{"ipv4-mapped multicast", "::ffff:224.0.0.1"},
		{"ipv4-mapped unspecified", "::ffff:0.0.0.0"},
		{"this-network low", "0.0.0.1"},
		{"this-network high", "0.255.255.255"},
		{"benchmark low", "198.18.0.1"},
		{"benchmark high", "198.19.255.255"},
		{"reserved low", "240.0.0.1"},
		{"reserved high", "255.255.255.255"},
		{"nat64", "64:ff9b::1"},
		{"nat64 embedded v4", "64:ff9b::8.8.8.8"},
		{"doc range v6", "2001:db8::1"},
		{"discard only", "100::1"},
		{"ipv4-mapped benchmark", "::ffff:198.18.0.1"},
		{"ipv4-mapped reserved", "::ffff:240.0.0.1"},
		{"ipv4-mapped this-network", "::ffff:0.1.2.3"},
	}
	allowed := []string{
		"8.8.8.8",
		"1.1.1.1",
		"172.15.255.255",
		"172.32.0.1",
		"100.63.255.255",
		"100.128.0.1",
		"11.0.0.1",
		"192.167.0.1",
		"169.255.0.1",
		"223.255.255.255",
		"203.0.113.10",
		"::ffff:8.8.8.8",
		"2001:4860:4860::8888",
	}
	for _, tc := range blocked {
		t.Run(tc.name, func(t *testing.T) {
			if !blockedIP(net.ParseIP(tc.ip)) {
				t.Fatalf("%s was allowed", tc.ip)
			}
			f := Fetcher{LookupIP: func(context.Context, string) ([]net.IP, error) {
				return []net.IP{net.ParseIP(tc.ip)}, nil
			}, DialContext: func(context.Context, string, string) (net.Conn, error) {
				t.Fatal("blocked address was dialed")
				return nil, errors.New("dialed")
			}}
			screenErr := f.screen(context.Background(), "http://"+literalHost(tc.ip)+"/secret")
			if strings.Contains(tc.ip, "::ffff:") && errors.Is(screenErr, ErrInvalidURL) {
				// Go's url.Parse refuses IPv4-mapped IPv6 literals before the
				// guard runs; the refusal is still a block.
			} else if !errors.Is(screenErr, ErrBlocked) {
				t.Fatalf("literal %s: %v", tc.ip, screenErr)
			}
			if err := f.screen(context.Background(), "http://blocked.example/secret"); !errors.Is(err, ErrBlocked) {
				t.Fatalf("dns %s: %v", tc.ip, err)
			}
		})
	}
	for _, ip := range allowed {
		if blockedIP(net.ParseIP(ip)) {
			t.Fatalf("public address blocked: %s", ip)
		}
	}
}

func TestGuardRejectsMixedPublicAndPrivateRecords(t *testing.T) {
	dialed := false
	f := Fetcher{
		LookupIP: func(context.Context, string) ([]net.IP, error) {
			return []net.IP{net.ParseIP("203.0.113.10"), net.ParseIP("127.0.0.1")}, nil
		},
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			dialed = true
			return nil, errors.New("dialed")
		},
	}
	err := f.screen(context.Background(), "http://mixed.example/page")
	if !errors.Is(err, ErrBlocked) || dialed {
		t.Fatalf("err=%v dialed=%v", err, dialed)
	}
}

func TestGuardRejectsBadURLs(t *testing.T) {
	f := Fetcher{}
	for _, raw := range []string{
		"",
		"not a url",
		"file:///etc/passwd",
		"ftp://example.com/",
		"http://user:pass@example.com/",
		"http://example.com:8080/",
		"https://example.com:8443/",
		"http://example.com:22/",
		"gopher://example.com/",
		"http://",
	} {
		if err := f.screen(context.Background(), raw); !errors.Is(err, ErrInvalidURL) {
			t.Fatalf("%q: %v", raw, err)
		}
	}
}

func TestGuardRedirectToPrivate(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/literal":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data", http.StatusFound)
		case "/dns":
			http.Redirect(w, r, "http://inside.example/secret", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(page.Close)

	var dialed []string
	f := Fetcher{
		LookupIP: func(_ context.Context, host string) ([]net.IP, error) {
			switch host {
			case "preview.example":
				return []net.IP{net.ParseIP("203.0.113.10")}, nil
			case "inside.example":
				return []net.IP{net.ParseIP("10.0.0.1")}, nil
			default:
				return nil, errors.New("nxdomain")
			}
		},
		DialContext: dialPage(page, &dialed),
	}
	for _, path := range []string{"/literal", "/dns"} {
		dialed = nil
		_, err := f.Fetch(context.Background(), "http://preview.example"+path)
		if !errors.Is(err, ErrBlocked) {
			t.Fatalf("%s: %v", path, err)
		}
		if len(dialed) != 1 || dialed[0] != "203.0.113.10:80" {
			t.Fatalf("%s dialed %v", path, dialed)
		}
	}
}

func TestGuardPinsCheckedIPAgainstRebinding(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<html><title>Pinned</title><main><p>Public page text.</p></main></html>`)
	}))
	t.Cleanup(page.Close)

	var lookups int
	var dialed []string
	f := Fetcher{
		LookupIP: func(context.Context, string) ([]net.IP, error) {
			lookups++
			if lookups == 1 {
				return []net.IP{net.ParseIP("203.0.113.77")}, nil
			}
			return []net.IP{net.ParseIP("127.0.0.1")}, nil
		},
		DialContext: dialPage(page, &dialed),
	}
	pageOut, err := f.Fetch(context.Background(), "http://rebind.example/article")
	if err != nil {
		t.Fatal(err)
	}
	if lookups != 1 {
		t.Fatalf("lookup count = %d, dialed %v", lookups, dialed)
	}
	if len(dialed) != 1 || dialed[0] != "203.0.113.77:80" {
		t.Fatalf("dialed %v", dialed)
	}
	if pageOut.Title != "Pinned" || !strings.Contains(pageOut.Text, "Public page text") {
		t.Fatalf("page = %+v", pageOut)
	}
}

func TestGuardRechecksEveryRedirectAndStopsAfterThree(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a":
			http.Redirect(w, r, "http://preview.example/b", http.StatusFound)
		case "/b":
			http.Redirect(w, r, "http://second.example/c", http.StatusFound)
		case "/c":
			http.Redirect(w, r, "http://preview.example/ok", http.StatusFound)
		case "/d":
			http.Redirect(w, r, "http://preview.example/e", http.StatusFound)
		case "/e":
			http.Redirect(w, r, "http://preview.example/f", http.StatusFound)
		case "/f":
			http.Redirect(w, r, "http://preview.example/g", http.StatusFound)
		case "/g":
			http.Redirect(w, r, "http://preview.example/too-far", http.StatusFound)
		case "/ok":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><title>Landed</title><main><p>Hello from the last page.</p></main></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(page.Close)

	var dialed []string
	f := Fetcher{
		LookupIP: func(_ context.Context, host string) ([]net.IP, error) {
			switch host {
			case "preview.example":
				return []net.IP{net.ParseIP("203.0.113.10")}, nil
			case "second.example":
				return []net.IP{net.ParseIP("203.0.113.88")}, nil
			default:
				return nil, errors.New("nxdomain")
			}
		},
		DialContext: dialPage(page, &dialed),
	}
	got, err := f.Fetch(context.Background(), "http://preview.example/a")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Landed" {
		t.Fatalf("title = %q", got.Title)
	}
	want := []string{"203.0.113.10:80", "203.0.113.10:80", "203.0.113.88:80", "203.0.113.10:80"}
	if strings.Join(dialed, ",") != strings.Join(want, ",") {
		t.Fatalf("dialed %v", dialed)
	}

	dialed = nil
	_, err = f.Fetch(context.Background(), "http://preview.example/d")
	if !errors.Is(err, ErrFetch) {
		t.Fatalf("fourth redirect: %v dialed %v", err, dialed)
	}
	if len(dialed) != 4 {
		t.Fatalf("fourth redirect dialed %v", dialed)
	}
}

func TestFetchRejectsNonHTMLAndHugeBody(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"ok":true}`)
		case "/big":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write(make([]byte, maxBody+1))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(page.Close)
	var dialed []string
	f := Fetcher{
		LookupIP:    func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("203.0.113.10")}, nil },
		DialContext: dialPage(page, &dialed),
	}
	if _, err := f.Fetch(context.Background(), "http://preview.example/json"); !errors.Is(err, ErrFetch) {
		t.Fatalf("json: %v", err)
	}
	if _, err := f.Fetch(context.Background(), "http://preview.example/big"); !errors.Is(err, ErrFetch) {
		t.Fatalf("big: %v", err)
	}
}

func TestExtractTitleAndMainText(t *testing.T) {
	raw := `<html><head><title>Inbox &amp; Mail</title><style>body{color:red}</style></head>
<body><nav>skip me</nav><main><p>First paragraph.</p><script>secret()</script><p>Second paragraph.</p></main></body></html>`
	title, text := extractPage(raw)
	if title != "Inbox & Mail" {
		t.Fatalf("title = %q", title)
	}
	if strings.Contains(text, "secret") || strings.Contains(text, "skip me") || strings.Contains(text, "color") {
		t.Fatalf("text = %q", text)
	}
	if !strings.Contains(text, "First paragraph.") || !strings.Contains(text, "Second paragraph.") {
		t.Fatalf("text = %q", text)
	}
	if !strings.Contains(text, "\n\n") {
		t.Fatalf("paragraphs were collapsed: %q", text)
	}
}

func TestFetchDocumentReadsPlainTextAndRefusesCrossHost(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/offer-rails.txt":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "token-line\n")
		case "/away":
			http.Redirect(w, r, "http://other.example/token", http.StatusFound)
		case "/scheme":
			http.Redirect(w, r, "https://preview.example/.well-known/offer-rails.txt", http.StatusFound)
		case "/port":
			http.Redirect(w, r, "http://preview.example:443/token", http.StatusFound)
		case "/same":
			http.Redirect(w, r, "http://preview.example/.well-known/offer-rails.txt", http.StatusFound)
		case "/token":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, "stolen\n")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(page.Close)
	var dialed []string
	f := Fetcher{
		LookupIP: func(_ context.Context, host string) ([]net.IP, error) {
			switch host {
			case "preview.example":
				return []net.IP{net.ParseIP("203.0.113.10")}, nil
			case "other.example":
				return []net.IP{net.ParseIP("203.0.113.88")}, nil
			default:
				return nil, errors.New("nxdomain")
			}
		},
		DialContext: dialPage(page, &dialed),
	}
	doc, err := f.FetchDocument(context.Background(), "http://preview.example/.well-known/offer-rails.txt")
	if err != nil || string(doc.Body) != "token-line\n" || !strings.Contains(doc.ContentType, "text/plain") {
		t.Fatalf("document: %v %q %q", err, doc.ContentType, doc.Body)
	}
	if len(dialed) != 1 || dialed[0] != "203.0.113.10:80" {
		t.Fatalf("dialed %v", dialed)
	}
	dialed = nil
	_, err = f.FetchDocument(context.Background(), "http://preview.example/away")
	if !errors.Is(err, ErrFetch) {
		t.Fatalf("cross-host redirect: %v", err)
	}
	for _, address := range dialed {
		if strings.HasPrefix(address, "203.0.113.88") {
			t.Fatalf("cross-host redirect was dialed: %v", dialed)
		}
	}
	dialed = nil
	_, err = f.FetchDocument(context.Background(), "http://preview.example/scheme")
	if !errors.Is(err, ErrFetch) || strings.Contains(strings.Join(dialed, ","), ":443") {
		t.Fatalf("scheme change: %v dialed %v", err, dialed)
	}
	dialed = nil
	_, err = f.FetchDocument(context.Background(), "http://preview.example/port")
	if !errors.Is(err, ErrFetch) || strings.Contains(strings.Join(dialed, ","), ":443") {
		t.Fatalf("port change: %v dialed %v", err, dialed)
	}
	dialed = nil
	doc, err = f.FetchDocument(context.Background(), "http://preview.example/same")
	if err != nil || string(doc.Body) != "token-line\n" {
		t.Fatalf("same-host redirect: %v %q dialed %v", err, doc.Body, dialed)
	}

	blocked := Fetcher{
		LookupIP: func(context.Context, string) ([]net.IP, error) {
			return []net.IP{net.ParseIP("127.0.0.1")}, nil
		},
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("blocked address was dialed")
			return nil, errors.New("dialed")
		},
	}
	if _, err := blocked.FetchDocument(context.Background(), "http://preview.example/secret"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("blocked: %v", err)
	}
}

func TestTransportSpeaksHTTP1(t *testing.T) {
	client := (Fetcher{}).client(&pinSet{hosts: map[string]net.IP{}})
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("preview client has no http transport")
	}
	if transport.ForceAttemptHTTP2 {
		t.Fatal("preview transport offers http2")
	}
	if _, offered := transport.TLSNextProto["h2"]; offered || len(transport.TLSNextProto) != 0 {
		t.Fatalf("TLSNextProto = %#v", transport.TLSNextProto)
	}
	if transport.TLSClientConfig == nil {
		t.Fatal("preview transport has no tls config")
	}
	got := transport.TLSClientConfig.NextProtos
	if len(got) != 1 || got[0] != "http/1.1" {
		t.Fatalf("NextProtos = %v", got)
	}
}

func TestSocialHostsChooseTheOEmbedEndpoint(t *testing.T) {
	cases := []struct {
		raw  string
		kind string
		host string
	}{
		{"https://twitter.com/jack/status/20", kindTwitter, "publish.twitter.com"},
		{"https://x.com/jack/status/20", kindTwitter, "publish.twitter.com"},
		{"https://mobile.twitter.com/jack/status/20", kindTwitter, "publish.twitter.com"},
		{"https://Mobile.X.com/jack/status/20", kindTwitter, "publish.twitter.com"},
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", kindYouTube, "www.youtube.com"},
		{"https://youtu.be/dQw4w9WgXcQ", kindYouTube, "www.youtube.com"},
		{"https://m.youtube.com/watch?v=abc", kindYouTube, "www.youtube.com"},
		{"https://music.youtube.com/watch?v=abc", kindYouTube, "www.youtube.com"},
		{"https://nottwitter.com/jack/status/20", kindHTML, "nottwitter.com"},
		{"https://twitter.com.evil.com/jack/status/20", kindHTML, "twitter.com.evil.com"},
		{"http://example.com/post", kindHTML, "example.com"},
	}
	for _, tc := range cases {
		parsed, err := parsePublicURL(tc.raw)
		if err != nil {
			t.Fatalf("%s: %v", tc.raw, err)
		}
		target, kind := embedTarget(parsed)
		if kind != tc.kind {
			t.Fatalf("%s kind = %s", tc.raw, kind)
		}
		got, err := url.Parse(target)
		if err != nil {
			t.Fatal(err)
		}
		if got.Hostname() != tc.host {
			t.Fatalf("%s host = %s", tc.raw, got.Hostname())
		}
		if kind != kindHTML && got.Query().Get("url") != parsed.String() {
			t.Fatalf("%s oembed url = %s", tc.raw, got.Query().Get("url"))
		}
	}
}

func TestFetchXPostFixtureYouTubeAndUnreadablePages(t *testing.T) {
	fixture, err := os.ReadFile("testdata/x_post_oembed.json")
	if err != nil {
		t.Fatal(err)
	}
	var dialed []string
	tlsPage := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "publish.twitter.com":
			if strings.Contains(r.URL.Query().Get("url"), "/status/404") {
				http.NotFound(w, r)
				return
			}
			http.Redirect(w, r, "https://publish.x.com/oembed?"+r.URL.RawQuery, http.StatusMovedPermanently)
		case "publish.x.com":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write(fixture)
		case "www.youtube.com":
			if r.URL.Query().Get("format") != "json" {
				t.Errorf("youtube format = %q", r.URL.Query().Get("format"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"title":"Rick Astley - Never Gonna Give You Up (Official Video) (4K Remaster)","author_name":"Rick Astley","thumbnail_url":"https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg","html":"<iframe></iframe>"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(tlsPage.Close)
	secure := Fetcher{
		LookupIP:        func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("203.0.113.10")}, nil },
		DialContext:     dialPage(tlsPage, &dialed),
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	dialed = nil
	got, err := secure.Fetch(context.Background(), "https://twitter.com/jack/status/20")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "just setting up my twttr" || !strings.Contains(got.Text, "just setting up my twttr") || got.Image != "https://pbs.twimg.com/media/example.jpg" || got.Channel != "x" {
		t.Fatalf("x post = %+v", got)
	}
	if strings.Contains(got.Text, "widgets.js") {
		t.Fatalf("x post kept the widget script: %q", got.Text)
	}
	// Two dials follow the oEmbed redirect. The next two are the card:
	// syndication 404s on this fixture, then the post page 404s, so the
	// card source is none and the oEmbed image stays.
	if len(dialed) != 4 || !strings.HasSuffix(dialed[0], ":443") || got.Card.Source != cardSourceNone {
		t.Fatalf("x dialed %v card %q", dialed, got.Card.Source)
	}

	dialed = nil
	if _, err = secure.Fetch(context.Background(), "https://x.com/jack/status/404"); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("private oembed: %v", err)
	}

	dialed = nil
	video, err := secure.Fetch(context.Background(), "https://youtu.be/dQw4w9WgXcQ")
	if err != nil {
		t.Fatal(err)
	}
	if video.Title != "Rick Astley - Never Gonna Give You Up (Official Video) (4K Remaster)" || !strings.Contains(video.Text, "Rick Astley") || video.Channel != "youtube" || video.Image != "https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg" {
		t.Fatalf("youtube = %+v", video)
	}

	htmlPage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/og":
			_, _ = io.WriteString(w, `<html><head><title>Browser title</title><meta property="og:title" content="OG Title"><meta property="og:description" content="A kiln for ceramic glaze tests."><meta name="description" content="A kiln for ceramic glaze tests."><meta property="article:tag" content="ceramics"></head><body><main><p>Visible kiln notes.</p></main></body></html>`)
		case "/empty":
			_, _ = io.WriteString(w, `<html><head><title>Empty</title></head><body> </body></html>`)
		case "/login":
			_, _ = io.WriteString(w, `<html><head><title>Members</title></head><body><main><p>This account is private. Log in to continue.</p></main></body></html>`)
		case "/password":
			_, _ = io.WriteString(w, `<html><head><title>Members</title></head><body><main><p>Welcome back.</p><input type="password"></main></body></html>`)
		case "/login-meta":
			_, _ = io.WriteString(w, `<html><head><title>Members</title><meta property="og:description" content="`+strings.Repeat("ceramic glaze kiln notes ", 30)+`"></head><body><main><p>Log in to see this post.</p></main></body></html>`)
		case "/password-meta":
			_, _ = io.WriteString(w, `<html><head><title>Members</title><meta property="og:description" content="`+strings.Repeat("ceramic glaze kiln notes ", 30)+`"></head><body><main><p>Welcome back.</p><input type="password"></main></body></html>`)
		case "/form-login":
			_, _ = io.WriteString(w, `<html><head><meta property="og:description" content="`+strings.Repeat("ceramic glaze kiln notes ", 30)+`"></head><body><form><p>Log in to see this post.</p></form></body></html>`)
		case "/noscript-login":
			_, _ = io.WriteString(w, `<html><head><meta property="og:description" content="`+strings.Repeat("ceramic glaze kiln notes ", 30)+`"></head><body><noscript><p>Log in to see this post.</p><input type="password"></noscript><main><p>A short public note.</p></main></body></html>`)
		case "/mid-login":
			_, _ = io.WriteString(w, `<html><body><main><p>`+strings.Repeat("word ", 50)+`Log in to continue.</p></main></body></html>`)
		case "/long-password":
			_, _ = io.WriteString(w, `<html><body><main><p>`+strings.Repeat("word ", 90)+`A public note.</p><input type="password"></main></body></html>`)
		case "/title-signin":
			_, _ = io.WriteString(w, `<html><head><title>Browser title</title><meta property="og:title" content="Sign in"></head><body><main><p>A short public note about ceramic glaze.</p></main></body></html>`)
		case "/no-head-title":
			_, _ = io.WriteString(w, `<html><title>Sign in</title><body><main><p>A short public note about ceramic glaze.</p></main></body></html>`)
		case "/no-head-empty":
			_, _ = io.WriteString(w, `<html><title>Hello</title><body> </body></html>`)
		case "/script-password":
			_, _ = io.WriteString(w, `<html><body><script>var x = "</style><input type=\"password\">";</script><main><p>`+strings.Repeat("word ", 90)+`A public note.</p></main></body></html>`)
		case "/mention-password":
			_, _ = io.WriteString(w, `<html><body><!-- <input type="password"> --><main><p>A public note about the attribute type="password" and <a href="https://example.com/docs?type=password">this link</a>.</p></main></body></html>`)
		case "/unprotected-account":
			_, _ = io.WriteString(w, `<html><body><main><p>This unprotected account publishes notes on protected accounting.</p></main></body></html>`)
		case "/real-protected":
			_, _ = io.WriteString(w, `<html><body><main><p>This protected account is not public.</p></main></body></html>`)
		case "/head-script-wall":
			_, _ = io.WriteString(w, `<html><head><script>var x = "</head> Log in to continue <input type=\"password\">";</script><title>Notes</title></head><body><main><p>A short public note about ceramic glaze.</p></main></body></html>`)
		case "/long":
			_, _ = io.WriteString(w, `<html><head><title>Notes</title></head><body><main><p>`+strings.Repeat("word ", 90)+`This article mentions login once.</p></main></body></html>`)
		case "/bare":
			_, _ = io.WriteString(w, `<html><head><title>InboxPilot email inbox</title></head><body><p>A short public note.</p></body></html>`)
		case "/gone":
			http.NotFound(w, r)
		case "/denied":
			http.Error(w, "no", http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(htmlPage.Close)
	plain := Fetcher{
		LookupIP:    func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("203.0.113.10")}, nil },
		DialContext: dialPage(htmlPage, &dialed),
	}
	dialed = nil
	og, err := plain.Fetch(context.Background(), "http://nottwitter.com/og")
	if err != nil {
		t.Fatal(err)
	}
	if og.Title != "OG Title" || !strings.Contains(og.Text, "Visible kiln notes.") || !strings.Contains(og.Text, "A kiln for ceramic glaze tests.") || !strings.Contains(og.Text, "ceramics") {
		t.Fatalf("og = %+v", og)
	}
	if strings.Count(og.Text, "A kiln for ceramic glaze tests.") != 1 {
		t.Fatalf("description repeated: %q", og.Text)
	}
	if len(dialed) != 1 || dialed[0] != "203.0.113.10:80" {
		t.Fatalf("html dialed %v", dialed)
	}
	for _, path := range []string{"/empty", "/login", "/password", "/login-meta", "/password-meta", "/form-login", "/noscript-login", "/mid-login", "/long-password", "/no-head-empty", "/denied", "/real-protected"} {
		if _, err = plain.Fetch(context.Background(), "http://preview.example"+path); !errors.Is(err, ErrUnreadable) {
			t.Fatalf("%s: %v", path, err)
		}
	}
	long, err := plain.Fetch(context.Background(), "http://preview.example/long")
	if err != nil || !strings.Contains(long.Text, "login") {
		t.Fatalf("long article: %v %+v", err, long)
	}
	signIn, err := plain.Fetch(context.Background(), "http://preview.example/title-signin")
	if err != nil || signIn.Title != "Sign in" || !strings.Contains(signIn.Text, "A short public note about ceramic glaze.") {
		t.Fatalf("og title sign in: %v %+v", err, signIn)
	}
	bareTitle, err := plain.Fetch(context.Background(), "http://preview.example/no-head-title")
	if err != nil || !strings.Contains(bareTitle.Text, "A short public note about ceramic glaze.") {
		t.Fatalf("title without a head: %v %+v", err, bareTitle)
	}
	scripted, err := plain.Fetch(context.Background(), "http://preview.example/script-password")
	if err != nil || !strings.Contains(scripted.Text, "public note") {
		t.Fatalf("password inside a script: %v %+v", err, scripted)
	}
	mentioned, err := plain.Fetch(context.Background(), "http://preview.example/mention-password")
	if err != nil || !strings.Contains(mentioned.Text, `type="password"`) {
		t.Fatalf("password mentioned in public text: %v %+v", err, mentioned)
	}
	unprotected, err := plain.Fetch(context.Background(), "http://preview.example/unprotected-account")
	if err != nil || !strings.Contains(unprotected.Text, "unprotected account") || !strings.Contains(unprotected.Text, "protected accounting") {
		t.Fatalf("protected account without a word boundary: %v %+v", err, unprotected)
	}
	headScript, err := plain.Fetch(context.Background(), "http://preview.example/head-script-wall")
	if err != nil || !strings.Contains(headScript.Text, "A short public note about ceramic glaze.") || strings.Contains(headScript.Text, "Log in") {
		t.Fatalf("head script containing </head>: %v %+v", err, headScript)
	}
	if _, err = plain.Fetch(context.Background(), "http://preview.example/gone"); !errors.Is(err, ErrFetch) {
		t.Fatalf("html 404: %v", err)
	}
	evil, err := plain.Fetch(context.Background(), "http://twitter.com.evil.com/og")
	if err != nil || evil.Title != "OG Title" {
		t.Fatalf("lookalike host: %v %+v", err, evil)
	}
	bare, err := plain.Fetch(context.Background(), "http://preview.example/bare")
	if err != nil || !strings.Contains(bare.Text, "InboxPilot email inbox") || !strings.Contains(bare.Text, "A short public note.") {
		t.Fatalf("title was dropped from the match text: %v %+v", err, bare)
	}
}

func TestUnsupportedChannelsAreNotFetched(t *testing.T) {
	f := Fetcher{
		LookupIP: func(context.Context, string) ([]net.IP, error) {
			t.Fatal("unsupported host was resolved")
			return nil, errors.New("resolved")
		},
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("unsupported host was dialed")
			return nil, errors.New("dialed")
		},
	}
	cases := []struct {
		raw     string
		channel string
	}{
		{"https://instagram.com/p/abc", "instagram"},
		{"https://www.instagram.com/p/abc", "instagram"},
		{"https://m.instagram.com/reel/abc", "instagram"},
		{"https://www.linkedin.com/posts/abc", "linkedin"},
		{"https://lnkd.in/abc", "linkedin"},
		{"https://m.linkedin.com/in/abc", "linkedin"},
		{"https://www.pinterest.com/pin/1", "pinterest"},
		{"https://pin.it/abc", "pinterest"},
		{"https://www.pinterest.co.uk/pin/1", "pinterest"},
		{"https://www.tiktok.com/@a/video/1", "tiktok"},
		{"https://vm.tiktok.com/abc", "tiktok"},
		{"https://m.tiktok.com/@a", "tiktok"},
	}
	for _, tc := range cases {
		_, err := f.Fetch(context.Background(), tc.raw)
		var unsupported *ChannelError
		if !errors.As(err, &unsupported) || unsupported.Channel != tc.channel {
			t.Fatalf("%s: %v", tc.raw, err)
		}
	}
	lookalike := Fetcher{LookupIP: func(context.Context, string) ([]net.IP, error) {
		return nil, errors.New("nxdomain")
	}}
	if _, err := lookalike.Fetch(context.Background(), "https://notinstagram.com/p/abc"); errors.Is(err, ErrUnsupported) {
		t.Fatal("lookalike host was treated as instagram")
	}
	if _, err := lookalike.Fetch(context.Background(), "https://pinterest.com.evil.com/pin/1"); errors.Is(err, ErrUnsupported) {
		t.Fatal("lookalike host was treated as pinterest")
	}
}

func TestPreviewCacheReusesAPublicPage(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="https://cdn.example/cover.jpg"></head><body><main><p>Cached public note.</p></main></body></html>`)
	}))
	t.Cleanup(page.Close)
	var lookups int
	f := Fetcher{
		UseCache: true,
		LookupIP: func(context.Context, string) ([]net.IP, error) {
			lookups++
			return []net.IP{net.ParseIP("203.0.113.10")}, nil
		},
		DialContext: dialPage(page, new([]string)),
	}
	first, err := f.Fetch(context.Background(), "http://cache.example/note")
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.Fetch(context.Background(), "http://cache.example/note")
	if err != nil {
		t.Fatal(err)
	}
	if lookups != 1 || first.Text != second.Text || first.Image != "https://cdn.example/cover.jpg" {
		t.Fatalf("lookups %d first %+v second %+v", lookups, first, second)
	}
}

func TestPublicImageDropsUnsafeTargets(t *testing.T) {
	drop := []string{
		"http://127.0.0.1/secret.png",
		"http://2130706433/secret.png",         // decimal 127.0.0.1
		"http://0x7f000001/secret.png",         // hex 127.0.0.1
		"http://0177.0.0.1/secret.png",         // octal 127.0.0.1
		"http://127.0.0.1./secret.png",         // trailing-dot IPv4
		"http://[::1]/secret.png",              // loopback IPv6
		"http://[::ffff:127.0.0.1]/secret.png", // IPv4-mapped IPv6
		"http://192.168.1.20/secret.png",       // public-lookup literal IPs are all dropped
		"http://203.0.113.9/secret.png",
		"data:image/gif;base64,aaaa",
		"ftp://cdn.example/cover.jpg",
		"https://user@cdn.example/cover.jpg",
		"https://user:pass@cdn.example/cover.jpg",
		"https://cdn.example:444/cover.jpg",
		"http://cdn.example:8080/cover.jpg",
		"https://localhost/cover.jpg",
		"https://app.localhost/cover.jpg",
		"https://printer.local/cover.jpg",
		"https://service.internal/cover.jpg",
	}
	for _, raw := range drop {
		if got := publicImageURL(raw); got != "" {
			t.Errorf("publicImageURL(%q) = %q, want empty", raw, got)
		}
	}
	keep := map[string]string{
		"https://cdn.example/cover.jpg":          "https://cdn.example/cover.jpg",
		"https://CDN.EXAMPLE./cover.jpg":         "https://cdn.example/cover.jpg",
		"http://cdn.example:80/cover.jpg":        "http://cdn.example:80/cover.jpg",
		"https://cdn.example:443/cover.jpg":      "https://cdn.example:443/cover.jpg",
		"https://images.example/a%20b/cover.jpg": "https://images.example/a%20b/cover.jpg",
	}
	for raw, want := range keep {
		if got := publicImageURL(raw); got != want {
			t.Errorf("publicImageURL(%q) = %q, want %q", raw, got, want)
		}
	}
}

func literalHost(ip string) string {
	if strings.Contains(ip, ":") {
		return "[" + ip + "]"
	}
	return ip
}

func dialPage(page *httptest.Server, dialed *[]string) func(context.Context, string, string) (net.Conn, error) {
	var mu sync.Mutex
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		mu.Lock()
		*dialed = append(*dialed, address)
		mu.Unlock()
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		if blockedIP(net.ParseIP(host)) {
			return nil, errors.New("dialed blocked " + address)
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp", page.Listener.Addr().String())
	}
}
