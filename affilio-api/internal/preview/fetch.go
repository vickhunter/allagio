// Package preview fetches a public HTML page without storing it.
// The dialer uses the IP that passed the address check, so a DNS record
// that changes between the check and the connection cannot retarget the fetch.
package preview

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"html"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	xhtml "golang.org/x/net/html"
)

const (
	fetchTimeout = 5 * time.Second
	maxBody      = 2 << 20
	maxRedirects = 3
	maxURLBytes  = 2048
)

var (
	// ErrInvalidURL is a URL the preview will not request.
	ErrInvalidURL = errors.New("invalid url")
	// ErrBlocked is a host that resolves to a non-public address.
	ErrBlocked = errors.New("blocked address")
	// ErrFetch is a page that could not be read as HTML.
	ErrFetch = errors.New("fetch failed")
	// ErrUnreadable is a private post, a login wall, or a page with no text.
	ErrUnreadable = errors.New("unreadable or private")
	// ErrUnsupported is a host the preview does not fetch.
	ErrUnsupported = errors.New("channel unsupported")
)

// ChannelError is a host the preview recognizes and does not fetch.
type ChannelError struct {
	Channel string
}

func (e *ChannelError) Error() string { return "channel unsupported" }

func (e *ChannelError) Unwrap() error { return ErrUnsupported }

const (
	kindHTML    = "html"
	kindTwitter = "twitter"
	kindYouTube = "youtube"
)

// Page is the title and visible text of a public HTML page.
type Page struct {
	Title   string
	Text    string
	Author  string
	Image   string
	URL     string
	Channel string
	// Card is the X post card. It is set only for channel x.
	Card XCard
	// Video is the YouTube card. It is set only for channel youtube.
	Video VideoCard
	// Article is the blog card. It is set only for channel blog.
	Article ArticleCard
}

// Document is the raw body of one public response.
type Document struct {
	Body        []byte
	ContentType string
	FinalURL    string
}

// Fetcher GETs one public page. A zero Fetcher uses the process resolver and dialer.
// TLSClientConfig is for tests that terminate TLS locally. Leave it nil so the
// live client keeps verifying certificates.
type Fetcher struct {
	LookupIP        func(ctx context.Context, host string) ([]net.IP, error)
	DialContext     func(ctx context.Context, network, address string) (net.Conn, error)
	TLSClientConfig *tls.Config
	// UseCache keeps a short-lived copy of a successful public preview.
	// Tests leave it false. The live server turns it on.
	UseCache bool
	// FixtureOrigin is one loopback origin a load-mode process may fetch,
	// including a port other than 80 or 443. Empty means every loopback
	// address stays blocked.
	FixtureOrigin *url.URL
	// FixtureOnly rejects every URL outside FixtureOrigin. Load mode sets
	// it so a preview cannot leave the machine.
	FixtureOnly bool
}

const previewCacheTTL = 45 * time.Second

type previewCacheEntry struct {
	page    Page
	expires time.Time
}

type previewCache struct {
	mu    sync.Mutex
	items map[string]previewCacheEntry
}

var livePreviewCache = &previewCache{items: map[string]previewCacheEntry{}}

func (c *previewCache) get(key string, now time.Time) (Page, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.items[key]
	if !ok || !now.Before(item.expires) {
		if ok {
			delete(c.items, key)
		}
		return Page{}, false
	}
	return item.page, true
}

func (c *previewCache) set(key string, page Page, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) >= 64 {
		for stored, item := range c.items {
			if !now.Before(item.expires) {
				delete(c.items, stored)
			}
		}
	}
	if len(c.items) >= 64 {
		for stored := range c.items {
			delete(c.items, stored)
			break
		}
	}
	c.items[key] = previewCacheEntry{page: page, expires: now.Add(previewCacheTTL)}
}

// Fetch downloads rawURL and returns its title and main text.
// An X or Twitter post is read from the public oEmbed endpoint. A YouTube
// URL is read from YouTube's oEmbed endpoint. Any other URL is the HTML page,
// including its Open Graph and description tags. It does not log the URL or the body.
func (f Fetcher) Fetch(ctx context.Context, rawURL string) (Page, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	pageURL, err := f.parseTarget(rawURL)
	if err != nil {
		return Page{}, err
	}
	if channel, unsupported := unsupportedChannel(pageURL.Hostname()); unsupported {
		return Page{Channel: channel}, &ChannelError{Channel: channel}
	}
	cacheKey := pageURL.String()
	if f.UseCache {
		if cached, ok := livePreviewCache.get(cacheKey, time.Now()); ok {
			return cached, nil
		}
	}
	target, kind := embedTarget(pageURL)
	pins := &pinSet{hosts: map[string]net.IP{}}
	if err = f.admit(ctx, pins, target); err != nil {
		return Page{Channel: channelFor(pageURL, kind, "")}, err
	}

	client := f.client(pins)
	defer client.CloseIdleConnections()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return Page{}, ErrInvalidURL
	}
	req.Header.Set("User-Agent", "Allagio-Preview/1.0")
	if kind == kindHTML {
		req.Header.Set("Accept", "text/html")
	} else {
		req.Header.Set("Accept", "application/json")
	}

	resp, err := client.Do(req)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
			resp.Body.Close()
		}
		return Page{Channel: channelFor(pageURL, kind, "")}, classify(err)
	}
	defer resp.Body.Close()
	if unreadableStatus(kind, resp.StatusCode) {
		return Page{Channel: channelFor(pageURL, kind, "")}, ErrUnreadable
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Page{Channel: channelFor(pageURL, kind, "")}, ErrFetch
	}
	if resp.ContentLength > maxBody {
		return Page{Channel: channelFor(pageURL, kind, "")}, ErrFetch
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return Page{Channel: channelFor(pageURL, kind, "")}, ErrFetch
	}
	if kind == kindHTML {
		if !htmlContent(resp.Header.Get("Content-Type")) {
			return Page{Channel: channelFor(pageURL, kind, "")}, ErrFetch
		}
		page, err := pageFromHTML(string(body))
		if err != nil {
			page.Channel = channelFor(pageURL, kind, string(body))
			return page, err
		}
		final := pageURL
		if resp.Request != nil && resp.Request.URL != nil && hostSafe(pageURL, resp.Request.URL) {
			final = resp.Request.URL
		}
		page.Image = pageImageURL(string(body), final.String())
		page.URL = final.String()
		page.Channel = channelFor(pageURL, kind, string(body))
		if page.Channel == "blog" {
			if text := blogPreviewText(string(body)); text != "" {
				page.Text = text
			}
			page.Article = articleFromHTML(string(body), final, page.Title)
		}
		return f.remember(cacheKey, page), nil
	}
	if !jsonContent(resp.Header.Get("Content-Type")) {
		if htmlContent(resp.Header.Get("Content-Type")) {
			return Page{Channel: channelFor(pageURL, kind, "")}, ErrUnreadable
		}
		return Page{Channel: channelFor(pageURL, kind, "")}, ErrFetch
	}
	page, err := pageFromOEmbed(kind, body)
	if err != nil {
		page.Channel = channelFor(pageURL, kind, "")
		return page, err
	}
	page.URL = pageURL.String()
	page.Channel = channelFor(pageURL, kind, "")
	if page.Channel == "x" {
		// The card read has its own budget, inside the 3s cap, so a
		// syndication or page-source hang cannot hold the preview open.
		cardCtx, cancel := context.WithTimeout(ctx, xCardTimeout)
		page.Card = f.readXCard(cardCtx, pageURL)
		cancel()
		if page.Image == "" {
			page.Image = page.Card.absoluteImage()
		}
	}
	if page.Channel == "youtube" {
		// The og read has its own budget, inside the 3s card budget, so a
		// watch-page hang cannot hold the preview open.
		cardCtx, cancel := context.WithTimeout(ctx, xCardTimeout)
		page = f.attachYouTube(cardCtx, pageURL, page)
		cancel()
	}
	return f.remember(cacheKey, page), nil
}

func (f Fetcher) attachYouTube(ctx context.Context, pageURL *url.URL, page Page) Page {
	video := VideoCard{Title: cleanLine(page.Title), ChannelName: cleanLine(page.Author), Kind: "video"}
	if allowlistedImageURL(page.Image) {
		video.ThumbnailURL = page.Image
	}
	if pageURL != nil && ctx.Err() == nil {
		status, ctype, body, err := f.getPublic(ctx, pageURL.String(), "text/html")
		if err == nil && status >= 200 && status < 300 && htmlContent(ctype) && len(body) > 0 {
			metas := readMeta(string(body))
			if length := durationSeconds(firstMeta(metas, "og:video:duration")); length != nil {
				video.DurationS = length
			} else if length := durationSeconds(firstMeta(metas, "video:duration")); length != nil {
				video.DurationS = length
			}
			if video.ThumbnailURL == "" {
				if image := pageImageURL(string(body), pageURL.String()); allowlistedImageURL(image) {
					video.ThumbnailURL = image
				}
			}
		}
	}
	page.Video = video
	return page
}

func articleFromHTML(raw string, pageURL *url.URL, title string) ArticleCard {
	metas := readMeta(raw)
	article := ArticleCard{
		SiteName: cleanLine(firstMeta(metas, "og:site_name")),
		Title:    cleanLine(firstMeta(metas, "og:title")),
	}
	if article.Title == "" {
		article.Title = cleanLine(title)
	}
	if pageURL != nil {
		if image := pageImageURL(raw, pageURL.String()); sameHostImageURL(image, pageURL.String()) {
			article.ImageURL = image
		}
		if published, ok := isoTimestamp(firstMeta(metas, "article:published_time")); ok {
			article.Published = published
		}
	}
	return article
}

func (f Fetcher) remember(key string, page Page) Page {
	if f.UseCache && key != "" {
		livePreviewCache.set(key, page, time.Now())
	}
	return page
}

// FetchDocument downloads rawURL and returns the response body.
// A redirect that changes host, scheme, or port is refused, so the body is
// from the origin that was asked. It does not log the URL or the body.
func (f Fetcher) FetchDocument(ctx context.Context, rawURL string) (Document, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	pins := &pinSet{hosts: map[string]net.IP{}}
	if err := f.admit(ctx, pins, rawURL); err != nil {
		return Document{}, err
	}
	first, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return Document{}, ErrInvalidURL
	}

	client := f.clientFor(pins, first)
	defer client.CloseIdleConnections()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, first.String(), nil)
	if err != nil {
		return Document{}, ErrInvalidURL
	}
	req.Header.Set("User-Agent", "Allagio-Verify/1.0")
	req.Header.Set("Accept", "text/plain, text/html;q=0.9")

	resp, err := client.Do(req)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
			resp.Body.Close()
		}
		return Document{}, classify(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Document{}, ErrFetch
	}
	if resp.ContentLength > maxBody {
		return Document{}, ErrFetch
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return Document{}, ErrFetch
	}
	finalURL := ""
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return Document{Body: body, ContentType: resp.Header.Get("Content-Type"), FinalURL: finalURL}, nil
}

// client speaks HTTP/1.1 on the pinned address. Clearing TLSNextProto only
// disables the HTTP/2 transport. The cloned client still offers h2, and a
// server that accepts that offer answers with a preface the HTTP/1 reader
// rejects. NextProtos keeps the handshake on HTTP/1.1.
func (f Fetcher) client(pins *pinSet) *http.Client {
	return f.clientFor(pins, nil)
}

func (f Fetcher) clientFor(pins *pinSet, origin *url.URL) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.ForceAttemptHTTP2 = false
	transport.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	tlsConfig := &tls.Config{NextProtos: []string{"http/1.1"}}
	if f.TLSClientConfig != nil {
		tlsConfig = f.TLSClientConfig.Clone()
	}
	tlsConfig.NextProtos = []string{"http/1.1"}
	transport.TLSClientConfig = tlsConfig
	transport.TLSHandshakeTimeout = fetchTimeout
	transport.ResponseHeaderTimeout = fetchTimeout
	transport.DisableKeepAlives = true
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, splitErr := net.SplitHostPort(address)
		if splitErr != nil {
			return nil, ErrInvalidURL
		}
		ip, ok := pins.get(host)
		if !ok || (BlockedIP(ip) && !f.fixtureDial(host, port, ip)) {
			return nil, ErrBlocked
		}
		target := net.JoinHostPort(ip.String(), port)
		if f.DialContext != nil {
			return f.DialContext(ctx, network, target)
		}
		return (&net.Dialer{Timeout: fetchTimeout}).DialContext(ctx, network, target)
	}
	return &http.Client{
		Timeout:   fetchTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects+1 {
				return ErrFetch
			}
			if origin != nil && !sameDocumentOrigin(origin, req.URL) {
				return ErrFetch
			}
			return f.admit(req.Context(), pins, req.URL.String())
		},
	}
}

// screen is the address check Fetch runs before it dials.
func (f Fetcher) screen(ctx context.Context, rawURL string) error {
	if _, err := parsePublicURL(rawURL); err != nil {
		return err
	}
	return f.admit(ctx, &pinSet{hosts: map[string]net.IP{}}, rawURL)
}

func (f Fetcher) admit(ctx context.Context, pins *pinSet, rawURL string) error {
	parsed, err := f.parseTarget(rawURL)
	if err != nil {
		return err
	}
	ip, err := f.resolveParsed(ctx, parsed)
	if err != nil {
		return err
	}
	pins.set(parsed.Hostname(), ip)
	return nil
}

func (f Fetcher) parseTarget(raw string) (*url.URL, error) {
	if f.fixtureURL(raw) {
		return parseFixtureURL(raw)
	}
	if f.FixtureOnly {
		return nil, ErrBlocked
	}
	return parsePublicURL(raw)
}

// AllowsFixture reports whether raw is the one loopback origin load mode may fetch.
func (f Fetcher) AllowsFixture(raw string) bool {
	return f.fixtureURL(raw)
}

func (f Fetcher) fixtureURL(raw string) bool {
	origin := f.FixtureOrigin
	if origin == nil || origin.Port() == "" {
		return false
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.User != nil || parsed.Hostname() == "" {
		return false
	}
	return strings.EqualFold(parsed.Scheme, origin.Scheme) &&
		strings.EqualFold(parsed.Hostname(), origin.Hostname()) &&
		parsed.Port() == origin.Port()
}

func parseFixtureURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxURLBytes || strings.ContainsAny(raw, "\r\n\t \\") {
		return nil, ErrInvalidURL
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.Hostname() == "" || parsed.User != nil {
		return nil, ErrInvalidURL
	}
	if parsed.Scheme != "http" || !opaquePath(parsed) || parsed.Port() == "" {
		return nil, ErrInvalidURL
	}
	if net.ParseIP(parsed.Hostname()) == nil {
		return nil, ErrInvalidURL
	}
	return parsed, nil
}

func (f Fetcher) resolveParsed(ctx context.Context, parsed *url.URL) (net.IP, error) {
	if f.fixtureURL(parsed.String()) {
		ip := net.ParseIP(parsed.Hostname())
		if ip == nil || !ip.IsLoopback() {
			return nil, ErrBlocked
		}
		return ip, nil
	}
	return f.resolve(ctx, parsed.Hostname())
}

func (f Fetcher) fixtureDial(host, port string, ip net.IP) bool {
	origin := f.FixtureOrigin
	if origin == nil || ip == nil || !ip.IsLoopback() || port == "" || port != origin.Port() {
		return false
	}
	name := strings.Trim(strings.TrimSuffix(host, "."), "[]")
	if !strings.EqualFold(name, origin.Hostname()) {
		return false
	}
	literal := net.ParseIP(origin.Hostname())
	return literal != nil && literal.Equal(ip)
}

func parsePublicURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > maxURLBytes {
		return nil, ErrInvalidURL
	}
	return parseFetchURL(raw)
}

func parseFetchURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 8192 || strings.ContainsAny(raw, "\r\n\t \\") {
		return nil, ErrInvalidURL
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.Hostname() == "" || parsed.User != nil {
		return nil, ErrInvalidURL
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, ErrInvalidURL
	}
	if !opaquePath(parsed) {
		return nil, ErrInvalidURL
	}
	port := parsed.Port()
	if port != "" && port != "80" && port != "443" {
		return nil, ErrInvalidURL
	}
	return parsed, nil
}

func opaquePath(parsed *url.URL) bool {
	return parsed.Opaque == ""
}

func (f Fetcher) resolve(ctx context.Context, host string) (net.IP, error) {
	host = strings.Trim(host, "[]")
	host = strings.TrimSuffix(host, ".")
	if ip := net.ParseIP(host); ip != nil {
		if BlockedIP(ip) {
			return nil, ErrBlocked
		}
		return ip, nil
	}
	lookup := f.LookupIP
	if lookup == nil {
		lookup = func(ctx context.Context, host string) ([]net.IP, error) {
			return net.DefaultResolver.LookupIP(ctx, "ip", host)
		}
	}
	ips, err := lookup(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, ErrFetch
	}
	var chosen net.IP
	for _, ip := range ips {
		if ip == nil || BlockedIP(ip) {
			return nil, ErrBlocked
		}
		if chosen == nil {
			chosen = ip
		}
	}
	if chosen == nil {
		return nil, ErrFetch
	}
	return chosen, nil
}

func classify(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrBlocked) {
		return ErrBlocked
	}
	if errors.Is(err, ErrInvalidURL) {
		return ErrInvalidURL
	}
	if errors.Is(err, ErrUnreadable) {
		return ErrUnreadable
	}
	return ErrFetch
}

func htmlContent(header string) bool {
	media, _, err := mime.ParseMediaType(header)
	return err == nil && strings.EqualFold(media, "text/html")
}

func jsonContent(header string) bool {
	media, _, err := mime.ParseMediaType(header)
	return err == nil && strings.EqualFold(media, "application/json")
}

type pinSet struct {
	mu    sync.Mutex
	hosts map[string]net.IP
}

func (p *pinSet) set(host string, ip net.IP) {
	p.mu.Lock()
	p.hosts[hostKey(host)] = append(net.IP(nil), ip...)
	p.mu.Unlock()
}

func (p *pinSet) get(host string) (net.IP, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	ip, ok := p.hosts[hostKey(host)]
	if !ok {
		return nil, false
	}
	return append(net.IP(nil), ip...), true
}

func sameDocumentOrigin(origin, next *url.URL) bool {
	if origin == nil || next == nil {
		return false
	}
	if !strings.EqualFold(origin.Scheme, next.Scheme) {
		return false
	}
	if hostKey(origin.Hostname()) != hostKey(next.Hostname()) {
		return false
	}
	return originPort(origin) == originPort(next)
}

func originPort(parsed *url.URL) string {
	if port := parsed.Port(); port != "" {
		return port
	}
	if strings.EqualFold(parsed.Scheme, "https") {
		return "443"
	}
	return "80"
}

func hostKey(host string) string {
	host = strings.Trim(host, "[]")
	host = strings.TrimSuffix(host, ".")
	return strings.ToLower(host)
}

var (
	cgnatNet = mustCIDR("100.64.0.0/10")
	// Reserved IPv4 ranges that are not covered by net.IP predicates:
	// this-network, IETF protocol assignments, benchmarking, and the
	// reserved/broadcast block.
	blockedNets = []*net.IPNet{
		mustCIDR("0.0.0.0/8"),
		mustCIDR("192.0.0.0/24"),
		mustCIDR("198.18.0.0/15"),
		mustCIDR("240.0.0.0/4"),
	}
	// Reserved IPv6 ranges the predicates miss.
	blockedV6Nets = []*net.IPNet{
		mustCIDR("64:ff9b::/96"),   // NAT64 — v4 space in disguise
		mustCIDR("64:ff9b:1::/48"), // local-use NAT64
		mustCIDR("2002::/16"),      // 6to4, also wraps v4 space
		mustCIDR("2001:db8::/32"),  // documentation range
		mustCIDR("100::/64"),       // discard-only
	}
)

func mustCIDR(cidr string) *net.IPNet {
	_, network, err := net.ParseCIDR(cidr)
	if err != nil {
		panic(err)
	}
	return network
}

// BlockedIP reports addresses an outbound request must not dial.
// IPv4-mapped IPv6 is unwrapped and judged as IPv4.
func BlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		if cgnatNet.Contains(v4) {
			return true
		}
		for _, network := range blockedNets {
			if network.Contains(v4) {
				return true
			}
		}
	}
	if ip.To4() == nil {
		for _, network := range blockedV6Nets {
			if network.Contains(ip) {
				return true
			}
		}
	}
	return false
}

var (
	titlePattern   = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	headPattern    = regexp.MustCompile(`(?is)<head\b[^>]*>.*?</head>`)
	mainPattern    = regexp.MustCompile(`(?is)<main\b[^>]*>(.*?)</main>`)
	articlePattern = regexp.MustCompile(`(?is)<article\b[^>]*>(.*?)</article>`)
	commentPattern = regexp.MustCompile(`(?s)<!--.*?-->`)
	dropPattern    = regexp.MustCompile(`(?is)<(script|style|noscript|nav|header|footer|form|svg|iframe|template)\b[^>]*>.*?</(script|style|noscript|nav|header|footer|form|svg|iframe|template)>`)
	scriptPattern  = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	stylePattern   = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`)
	breakPattern   = regexp.MustCompile(`(?i)</\s*(p|div|h[1-6]|li|section|article|main|blockquote|tr)\b[^>]*>|<\s*br\s*/?\s*>`)
	tagPattern     = regexp.MustCompile(`(?s)<[^>]+>`)
)

func extractPage(raw string) (string, string) {
	raw = commentPattern.ReplaceAllString(raw, " ")
	raw = stripScriptAndStyle(raw)
	title := ""
	if match := titlePattern.FindStringSubmatch(raw); match != nil {
		title = cleanLine(match[1])
	}
	source := headPattern.ReplaceAllString(raw, " ")
	source = titlePattern.ReplaceAllString(source, " ")
	if match := mainPattern.FindStringSubmatch(raw); match != nil {
		source = match[1]
	} else if match := articlePattern.FindStringSubmatch(raw); match != nil {
		source = match[1]
	}
	source = dropPattern.ReplaceAllString(source, " ")
	source = breakPattern.ReplaceAllString(source, "\n\n")
	source = tagPattern.ReplaceAllString(source, " ")
	source = html.UnescapeString(source)
	return title, normalizeParagraphs(source)
}

func cleanLine(raw string) string {
	raw = tagPattern.ReplaceAllString(raw, " ")
	raw = html.UnescapeString(raw)
	return strings.Join(strings.Fields(raw), " ")
}

func normalizeParagraphs(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	var paragraphs []string
	var current []string
	flush := func() {
		if len(current) == 0 {
			return
		}
		paragraphs = append(paragraphs, strings.Join(current, " "))
		current = nil
	}
	for _, line := range lines {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			flush()
			continue
		}
		current = append(current, line)
	}
	flush()
	text := strings.Join(paragraphs, "\n\n")
	runes := []rune(text)
	if len(runes) > 20000 {
		text = string(runes[:20000])
	}
	return text
}

func unsupportedChannel(host string) (string, bool) {
	switch {
	case hostIs(host, "instagram.com"):
		return "instagram", true
	case hostIs(host, "linkedin.com", "lnkd.in"):
		return "linkedin", true
	case pinterestHost(host):
		return "pinterest", true
	case hostIs(host, "tiktok.com"):
		return "tiktok", true
	default:
		return "", false
	}
}

func pinterestHost(host string) bool {
	host = hostKey(host)
	if hostIs(host, "pinterest.com", "pin.it") {
		return true
	}
	labels := strings.Split(host, ".")
	for i, label := range labels {
		if label != "pinterest" {
			continue
		}
		rest := labels[i+1:]
		if len(rest) == 1 || (len(rest) == 2 && len(rest[1]) == 2) {
			return true
		}
	}
	return false
}

func channelFor(page *url.URL, kind, raw string) string {
	switch kind {
	case kindTwitter:
		return "x"
	case kindYouTube:
		return "youtube"
	default:
		if articlePage(raw, page) {
			return "blog"
		}
		return "generic"
	}
}

func articlePage(raw string, page *url.URL) bool {
	if raw != "" {
		metas := readMeta(raw)
		og := strings.ToLower(firstMeta(metas, "og:type"))
		if og == "article" || strings.HasPrefix(og, "article.") {
			return true
		}
		if articlePattern.MatchString(raw) {
			return true
		}
	}
	if page == nil {
		return false
	}
	path := strings.Trim(page.EscapedPath(), "/")
	return strings.Contains(path, "/")
}

func hostSafe(original, final *url.URL) bool {
	if original == nil || final == nil {
		return false
	}
	if final.Scheme != "http" && final.Scheme != "https" {
		return false
	}
	a := strings.TrimPrefix(hostKey(original.Hostname()), "www.")
	b := strings.TrimPrefix(hostKey(final.Hostname()), "www.")
	return a != "" && a == b
}

func embedTarget(page *url.URL) (string, string) {
	host := page.Hostname()
	switch {
	case hostIs(host, "twitter.com", "x.com"):
		return "https://publish.twitter.com/oembed?url=" + url.QueryEscape(page.String()), kindTwitter
	case hostIs(host, "youtube.com", "youtu.be"):
		return "https://www.youtube.com/oembed?format=json&url=" + url.QueryEscape(page.String()), kindYouTube
	default:
		return page.String(), kindHTML
	}
}

func hostIs(host string, names ...string) bool {
	host = hostKey(host)
	for _, name := range names {
		if host == name || strings.HasSuffix(host, "."+name) {
			return true
		}
	}
	return false
}

func unreadableStatus(kind string, code int) bool {
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return true
	}
	return kind != kindHTML && code == http.StatusNotFound
}

// pageImageURL returns the og:image or twitter:image URL for a page,
// resolved against the page URL. Anything that is not an absolute
// http(s) image is dropped.
func pageImageURL(raw, rawURL string) string {
	metas := readMeta(raw)
	ref := firstMeta(metas, "og:image")
	if ref == "" {
		ref = firstMeta(metas, "twitter:image")
	}
	if ref == "" {
		return ""
	}
	base, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	resolved, err := base.Parse(strings.TrimSpace(ref))
	if err != nil || resolved == nil {
		return ""
	}
	return publicImageURL(resolved.String())
}

func pageFromHTML(raw string) (Page, error) {
	title, body := extractPage(raw)
	title, text := applyMeta(raw, title, body)
	if strings.TrimSpace(text) == "" || loginWall(raw) || botChallenge(text) {
		return Page{}, ErrUnreadable
	}
	if title != "" && !strings.Contains(text, title) {
		text = strings.TrimSpace(text + " " + title)
	}
	metas := readMeta(raw)
	author := firstMeta(metas, "author")
	if author == "" {
		author = firstMeta(metas, "article:author")
	}
	return Page{Title: title, Text: text, Author: author}, nil
}

// blogPreviewText is the card copy for a blog. It prefers og:description,
// then the meta description, then the first real paragraph of the article.
// Navigation, the table of contents, share rows, the byline, and progress
// chrome are removed by element, not by the words they happen to contain.
func blogPreviewText(raw string) string {
	metas := readMeta(raw)
	text := firstMeta(metas, "og:description")
	if text == "" {
		text = firstMeta(metas, "description")
	}
	if text == "" {
		text = firstBlogParagraph(raw)
	}
	return capPreviewText(text, 280)
}

func capPreviewText(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if limit <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	cut := string(runes[:limit])
	if i := strings.LastIndex(cut, " "); i > 0 {
		return strings.TrimSpace(cut[:i])
	}
	if runes[limit] == ' ' {
		return cut
	}
	if limit == 1 {
		return "…"
	}
	return string(runes[:limit-1]) + "…"
}

func firstBlogParagraph(raw string) string {
	doc, err := xhtml.Parse(strings.NewReader(raw))
	if err != nil {
		return ""
	}
	scope := firstScopedElement(doc, "article")
	if scope == nil {
		scope = firstScopedElement(doc, "main")
	}
	if scope == nil {
		scope = firstRoleMain(doc)
	}
	if scope == nil {
		scope = firstScopedElement(doc, "body")
	}
	if scope == nil {
		scope = doc
	}
	text, _ := firstParagraphText(scope)
	return text
}

// firstScopedElement finds the first element with name in document order.
// Chrome subtrees do not supply the article scope: a template or related-posts
// card that itself uses <article> must not capture the fallback.
func firstScopedElement(node *xhtml.Node, name string) *xhtml.Node {
	if node.Type == xhtml.ElementNode {
		if chromeNode(node) {
			return nil
		}
		if strings.EqualFold(node.Data, name) {
			return node
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if found := firstScopedElement(child, name); found != nil {
			return found
		}
	}
	return nil
}

func firstRoleMain(node *xhtml.Node) *xhtml.Node {
	if node.Type == xhtml.ElementNode {
		if chromeNode(node) {
			return nil
		}
		if roleToken(node, "main") {
			return node
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if found := firstRoleMain(child); found != nil {
			return found
		}
	}
	return nil
}

const (
	postMetaMonthPattern       = `(?:(?:january|february|march|april|may|june|july|august|september|october|november|december|gennaio|febbraio|marzo|aprile|maggio|giugno|luglio|agosto|settembre|ottobre|novembre|dicembre)|(?:jan|feb|mar|apr|jun|jul|aug|sep|sept|oct|nov|dec|gen|mag|giu|lug|ago|set|ott|dic)\.?)`
	postMetaDateCorePattern    = `(?:\d{1,2}\s+` + postMetaMonthPattern + `\s+\d{4}|` + postMetaMonthPattern + `\s+\d{1,2},?\s+\d{4}|\d{4}-\d{1,2}-\d{1,2}|\d{1,2}/\d{1,2}/\d{4}|\d{1,2}\.\d{1,2}\.\d{4})`
	postMetaDatePattern        = `(?:(?:pubblicato(?:\s+il)?|published(?:\s+on)?|updated(?:\s+on)?|aggiornato\s+il)\s*:?\s+)?` + postMetaDateCorePattern
	postMetaReadingUnitPattern = `(?:min|mins|minute|minutes|minuto|minuti)`
	postMetaReadingWordPattern = `(?:di\s+lettura|lettura|read|reading)`
	postMetaReadingPattern     = `(?:\d+\s+` + postMetaReadingUnitPattern + `(?:\s+` + postMetaReadingWordPattern + `)?|` + postMetaReadingWordPattern + `\s*:?\s*\d+\s+` + postMetaReadingUnitPattern + `)`
	postMetaNameWordPattern    = `[\p{L}][\p{L}'’-]*`
	postMetaBylinePattern      = `(?:(?:di|by|scritto\s+da|written\s+by|posted\s+by)\s+|(?:autore|author)\s*:\s*)` + postMetaNameWordPattern + `(?:\s+` + postMetaNameWordPattern + `){0,4}`
	postMetaItemPattern        = `(?:` + postMetaDatePattern + `|` + postMetaReadingPattern + `|` + postMetaBylinePattern + `)`
)

var postMetaLinePattern = regexp.MustCompile(`(?i)^` + postMetaItemPattern + `(?:\s*[·•|—–,-]\s*` + postMetaItemPattern + `)*$`)

func postMetaParagraph(text string) bool {
	return postMetaLinePattern.MatchString(strings.Join(strings.Fields(text), " "))
}

// firstParagraphText returns the first non-empty paragraph in the scoped
// subtree. Chrome is skipped structurally, so a short real paragraph is not
// discarded in favor of a later long one.
func firstParagraphText(node *xhtml.Node) (string, bool) {
	if node.Type == xhtml.ElementNode {
		if chromeNode(node) {
			return "", false
		}
		if strings.EqualFold(node.Data, "p") {
			text := elementText(node)
			if text == "" || timeOnlyParagraph(node) || postMetaParagraph(text) {
				return "", false
			}
			return text, true
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if text, ok := firstParagraphText(child); ok {
			return text, true
		}
	}
	return "", false
}

// timeOnlyParagraph reports whether every non-whitespace, non-punctuation
// character of visible paragraph text belongs to a time element. Such a
// paragraph is a date line; an inline time inside a sentence is content.
func timeOnlyParagraph(node *xhtml.Node) bool {
	timeText := false
	outsideText := false
	var walk func(*xhtml.Node, bool)
	walk = func(current *xhtml.Node, inTime bool) {
		if current.Type == xhtml.TextNode {
			for _, r := range current.Data {
				if unicode.IsSpace(r) || unicode.IsPunct(r) {
					continue
				}
				if inTime {
					timeText = true
				} else {
					outsideText = true
				}
			}
			return
		}
		if current.Type != xhtml.ElementNode && current.Type != xhtml.DocumentNode {
			return
		}
		if current.Type == xhtml.ElementNode {
			if chromeNode(current) {
				return
			}
			if strings.EqualFold(current.Data, "time") {
				inTime = true
			}
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child, inTime)
		}
	}
	walk(node, false)
	return timeText && !outsideText
}

// elementText is the visible text of one element after inert and chrome
// descendants are removed. The parser has already resolved character
// references, and Fields normalizes the remaining whitespace.
func elementText(node *xhtml.Node) string {
	var out strings.Builder
	writeElementText(node, &out)
	return strings.Join(strings.Fields(out.String()), " ")
}

func writeElementText(node *xhtml.Node, out *strings.Builder) {
	if node.Type == xhtml.TextNode {
		out.WriteString(node.Data)
		return
	}
	if node.Type != xhtml.ElementNode && node.Type != xhtml.DocumentNode {
		return
	}
	if node.Type == xhtml.ElementNode {
		if chromeNode(node) {
			return
		}
		if strings.EqualFold(node.Data, "br") {
			out.WriteByte(' ')
			return
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		writeElementText(child, out)
	}
}

func chromeNode(node *xhtml.Node) bool {
	if node.Type != xhtml.ElementNode {
		return false
	}
	switch strings.ToLower(node.Data) {
	case "nav", "aside", "header", "footer", "form", "dialog", "template", "noscript", "script", "style", "svg", "iframe":
		return true
	}
	if roleToken(node, "navigation") {
		return true
	}
	return chromeTokens(nodeAttr(node, "class")) || chromeTokens(nodeAttr(node, "id"))
}

func chromeTokens(value string) bool {
	for _, token := range strings.Fields(value) {
		if chromeClassToken(token) {
			return true
		}
	}
	return false
}

// chromeClassToken matches complete class tokens, or complete hyphen/underscore
// separated token parts. It deliberately does not substring-match: "protocol"
// is not a TOC and "metadataish" is not automatically post meta.
func chromeClassToken(token string) bool {
	token = strings.ToLower(strings.TrimSpace(token))
	token = strings.ReplaceAll(token, "_", "-")
	if token == "" {
		return false
	}
	switch token {
	case "toc", "table-of-contents", "tableofcontents", "share", "byline", "meta", "progress", "reading-progress", "readingprogress",
		"postmeta", "entrymeta", "comments", "comment", "cookie", "newsletter", "related", "date", "published", "posted":
		return true
	}
	for _, marker := range []string{"toc", "table-of-contents", "share", "byline", "meta", "progress", "cookie", "newsletter", "related", "comments", "comment", "date", "published", "posted"} {
		if separatedToken(token, marker) {
			return true
		}
	}
	return false
}

// separatedToken reports a marker at a hyphen boundary, never inside another
// word. It catches suffixes and prefixes such as post-meta and toc-container
// without matching the toc inside protocol.
func separatedToken(token, marker string) bool {
	return strings.HasPrefix(token, marker+"-") ||
		strings.HasSuffix(token, "-"+marker) ||
		strings.Contains(token, "-"+marker+"-")
}

func roleToken(node *xhtml.Node, want string) bool {
	for _, role := range strings.Fields(nodeAttr(node, "role")) {
		if strings.EqualFold(role, want) {
			return true
		}
	}
	return false
}

func nodeAttr(node *xhtml.Node, name string) string {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, name) {
			return attr.Val
		}
	}
	return ""
}

func pageFromOEmbed(kind string, body []byte) (Page, error) {
	var doc struct {
		Title        string `json:"title"`
		AuthorName   string `json:"author_name"`
		HTML         string `json:"html"`
		ThumbnailURL string `json:"thumbnail_url"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return Page{}, ErrFetch
	}
	thumbnail := publicImageURL(doc.ThumbnailURL)
	if kind == kindYouTube {
		title := cleanLine(doc.Title)
		author := cleanLine(doc.AuthorName)
		text := strings.TrimSpace(title + "\n\n" + author)
		if title == "" || strings.TrimSpace(text) == "" {
			return Page{}, ErrUnreadable
		}
		return Page{Title: title, Text: text, Author: author, Image: thumbnail}, nil
	}
	_, text := extractPage(doc.HTML)
	text = strings.TrimSpace(text)
	if text == "" {
		return Page{}, ErrUnreadable
	}
	title := cleanLine(doc.Title)
	if title == "" {
		title = text
		if i := strings.Index(title, "\n"); i >= 0 {
			title = strings.TrimSpace(title[:i])
		}
	}
	author := cleanLine(doc.AuthorName)
	if title == "" {
		title = author
	}
	return Page{Title: title, Text: text, Author: author, Image: thumbnail}, nil
}

var (
	metaPattern        = regexp.MustCompile(`(?i)<meta\b[^>]*>`)
	attrPattern        = regexp.MustCompile(`(?i)([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*("([^"]*)"|'([^']*)'|([^\s>]+))`)
	passwordPattern    = regexp.MustCompile(`(?i)\btype\s*=\s*['"]?password\b`)
	loginPhrasePattern = regexp.MustCompile(`(?i)(?:\blog[\s-]?in\b|\bsign[\s-]?in\b|\bprotected account\b|this account is private|tweets are protected|only subscribers can)`)
	elementNamePattern = regexp.MustCompile(`(?i)^</?\s*([a-z0-9]+)`)
)

func applyMeta(raw, title, text string) (string, string) {
	metas := readMeta(raw)
	if og := firstMeta(metas, "og:title"); og != "" {
		title = og
	} else if title == "" {
		if tw := firstMeta(metas, "twitter:title"); tw != "" {
			title = tw
		}
	}
	var extra []string
	seen := map[string]struct{}{}
	for _, key := range []string{"og:description", "twitter:description", "description"} {
		value := firstMeta(metas, key)
		if value == "" || strings.Contains(text, value) {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		extra = append(extra, value)
	}
	if tags := metas["article:tag"]; len(tags) > 0 {
		joined := strings.Join(tags, " ")
		if _, ok := seen[joined]; !ok && !strings.Contains(text, joined) {
			extra = append(extra, joined)
		}
	}
	if len(extra) == 0 {
		return title, text
	}
	block := strings.Join(extra, "\n\n")
	if strings.TrimSpace(text) == "" {
		return title, block
	}
	return title, text + "\n\n" + block
}

func readMeta(raw string) map[string][]string {
	out := map[string][]string{}
	for _, tag := range metaPattern.FindAllString(raw, -1) {
		attrs := map[string]string{}
		for _, match := range attrPattern.FindAllStringSubmatch(tag, -1) {
			value := match[3]
			if value == "" {
				value = match[4]
			}
			if value == "" {
				value = match[5]
			}
			attrs[strings.ToLower(match[1])] = strings.Join(strings.Fields(html.UnescapeString(value)), " ")
		}
		key := attrs["property"]
		if key == "" {
			key = attrs["name"]
		}
		key = strings.ToLower(strings.TrimSpace(key))
		if key == "" || attrs["content"] == "" {
			continue
		}
		out[key] = append(out[key], attrs["content"])
	}
	return out
}

func firstMeta(metas map[string][]string, key string) string {
	values := metas[key]
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

// publicImageURL keeps only absolute http(s) image URLs on public-looking
// hostnames. Image hosts are deliberately not resolved: a browser image load
// is made by the reader's browser, not by this server, so it is not server-
// side SSRF. Literal IPs are dropped in every form rather than classified,
// as are localhost-style names, userinfo, non-default ports, and non-http(s)
// schemes.
func publicImageURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return ""
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	if parsed.User != nil {
		return ""
	}
	port := parsed.Port()
	if port != "" && ((scheme == "http" && port != "80") || (scheme == "https" && port != "443")) {
		return ""
	}
	host := canonicalImageHost(parsed.Hostname())
	if host == "" || ipLiteralHost(host) || localhostImageName(host) {
		return ""
	}
	parsed.Host = host
	if port != "" {
		parsed.Host = host + ":" + port
	}
	return parsed.String()
}

func canonicalImageHost(host string) string {
	return strings.Trim(strings.ToLower(strings.TrimSpace(host)), ".")
}

func localhostImageName(host string) bool {
	return host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		host == "local" || strings.HasSuffix(host, ".local") ||
		host == "internal" || strings.HasSuffix(host, ".internal")
}

// ipLiteralHost recognizes canonical IPs plus the non-canonical IPv4 forms a
// browser may interpret as an address: one to four numeric parts, with decimal,
// octal, or hexadecimal parts. IPv4-mapped IPv6 is covered by net.ParseIP.
func ipLiteralHost(host string) bool {
	if host == "" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return true
	}
	if strings.Contains(host, ":") {
		return true
	}
	parts := strings.Split(host, ".")
	if len(parts) > 4 {
		return false
	}
	for _, part := range parts {
		if !numericIPv4Part(part) {
			return false
		}
	}
	return true
}

func numericIPv4Part(part string) bool {
	if part == "" {
		return false
	}
	lower := strings.ToLower(part)
	if strings.HasPrefix(lower, "0x") {
		if len(lower) == 2 {
			return false
		}
		for _, r := range lower[2:] {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
				return false
			}
		}
		return true
	}
	for _, r := range lower {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func botChallenge(text string) bool {
	challengeText := strings.ToLower(strings.Join(strings.Fields(text), " "))
	if len(strings.Fields(challengeText)) > 30 {
		return false
	}
	for _, phrase := range []string{
		"please wait while your request is being verified",
		"verify you are human",
		"checking your browser",
	} {
		if standalonePhrase(challengeText, phrase) {
			return true
		}
	}
	return false
}

func standalonePhrase(text, phrase string) bool {
	for start := 0; start < len(text); {
		offset := strings.Index(text[start:], phrase)
		if offset < 0 {
			return false
		}
		index := start + offset
		before := strings.TrimSpace(text[:index])
		after := strings.TrimSpace(text[index+len(phrase):])
		beforeBoundary := before == "" || strings.HasSuffix(before, ".") || strings.HasSuffix(before, "!") || strings.HasSuffix(before, "?") || strings.HasSuffix(before, "…")
		afterBoundary := after == "" || strings.HasPrefix(after, ".") || strings.HasPrefix(after, "!") || strings.HasPrefix(after, "?") || strings.HasPrefix(after, "…")
		if beforeBoundary && afterBoundary {
			return true
		}
		start = index + len(phrase)
	}
	return false
}

func loginWall(raw string) bool {
	if hasPasswordField(raw) {
		return true
	}
	visible := wallText(raw)
	if len(strings.Fields(visible)) >= 80 {
		return false
	}
	return loginPhrase(visible)
}

// hasPasswordField is true only for an input or textarea whose type is password.
// The words type="password" in prose, a link, or a comment are not a field.
func hasPasswordField(raw string) bool {
	raw = commentPattern.ReplaceAllString(raw, " ")
	raw = stripScriptAndStyle(raw)
	for _, tag := range tagPattern.FindAllString(raw, -1) {
		switch elementName(tag) {
		case "input", "textarea":
			if passwordPattern.MatchString(tag) {
				return true
			}
		}
	}
	return false
}

func elementName(tag string) string {
	match := elementNamePattern.FindStringSubmatch(tag)
	if match == nil {
		return ""
	}
	return strings.ToLower(match[1])
}

func stripScriptAndStyle(raw string) string {
	raw = scriptPattern.ReplaceAllString(raw, " ")
	return stylePattern.ReplaceAllString(raw, " ")
}

// wallText keeps nav, header, footer, form, and noscript copy. It drops the
// head, the title, scripts, and styles, so a title of "Sign in" is not a wall
// and a string inside a script is not a password field. Scripts and styles
// come out before the head is cut, so a head script that contains </head>
// cannot leak a sign-in phrase into the visible text.
func wallText(raw string) string {
	raw = commentPattern.ReplaceAllString(raw, " ")
	raw = stripScriptAndStyle(raw)
	raw = headPattern.ReplaceAllString(raw, " ")
	raw = titlePattern.ReplaceAllString(raw, " ")
	raw = tagPattern.ReplaceAllString(raw, " ")
	raw = html.UnescapeString(raw)
	return strings.Join(strings.Fields(raw), " ")
}

func loginPhrase(text string) bool {
	return loginPhrasePattern.MatchString(text)
}
