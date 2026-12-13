package handlers

import (
	"context"
	"html"
	"net"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"affilio-api/internal/services"
)

// Categories read from a signup domain's homepage are a suggestion. The
// domain is not verified at signup, so they are reported with
// categories_source page_unverified and prove nothing about who owns it.
const categoriesSourcePage = "page_unverified"

const (
	siteCategoryTTL      = 10 * time.Minute
	siteCategoryMaxHosts = 1024
	siteHomeMaxBytes     = 256 << 10
	siteHomeTimeout      = 2 * time.Second
	siteSeedMaxRunes     = 300
	siteHeadingMax       = 40
	siteCategoryMax      = 10
)

// readPublisherHome is the default homepage reader: https only, public
// addresses only, redirects only within the same site, 256 KiB, 2 s.
// Tests replace it so they never dial.
var readPublisherHome = func(ctx context.Context, rawURL string) (string, bool) {
	return (&services.ReadinessEngine{}).FetchSiteHome(ctx, rawURL, siteHomeMaxBytes)
}

var siteCategoryCacheInit sync.Mutex

type siteCategoryEntry struct {
	at         time.Time
	categories []string
}

// siteCategoryCache holds the categories read per domain for ten minutes, so
// repeated signups cannot make the host fetch the same third-party site again.
type siteCategoryCache struct {
	mu      sync.Mutex
	entries map[string]siteCategoryEntry
}

func (h *AgentEntry) siteCache() *siteCategoryCache {
	siteCategoryCacheInit.Lock()
	defer siteCategoryCacheInit.Unlock()
	if h.siteCategories == nil {
		h.siteCategories = &siteCategoryCache{entries: map[string]siteCategoryEntry{}}
	}
	return h.siteCategories
}

// claim returns cached categories for host. On a miss it records host as
// read now, so a concurrent signup does not fetch it a second time.
func (c *siteCategoryCache) claim(host string, now time.Time) ([]string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if entry, ok := c.entries[host]; ok && now.Sub(entry.at) < siteCategoryTTL {
		return entry.categories, true
	}
	if len(c.entries) >= siteCategoryMaxHosts {
		for key, entry := range c.entries {
			if now.Sub(entry.at) >= siteCategoryTTL {
				delete(c.entries, key)
			}
		}
		if len(c.entries) >= siteCategoryMaxHosts {
			return nil, true
		}
	}
	c.entries[host] = siteCategoryEntry{at: now}
	return nil, false
}

func (c *siteCategoryCache) store(host string, categories []string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[host] = siteCategoryEntry{at: now, categories: categories}
}

// categoriesFromSite suggests categories from the homepage of an unverified
// signup domain. An unsafe or invalid domain is never fetched. Any failure
// returns no categories; signup does not fail because of it.
func (h *AgentEntry) categoriesFromSite(ctx context.Context, domain string) []string {
	host, ok := publicSiteHost(domain)
	if !ok {
		return nil
	}
	cache := h.siteCache()
	if cached, hit := cache.claim(host, h.now()); hit {
		return append([]string(nil), cached...)
	}
	var categories []string
	if body, ok := h.readPublisherPage(ctx, "https://"+host+"/"); ok && body != "" {
		categories = categoriesFromPage(body, host)
	}
	cache.store(host, categories, h.now())
	return append([]string(nil), categories...)
}

func (h *AgentEntry) readPublisherPage(ctx context.Context, rawURL string) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, siteHomeTimeout)
	defer cancel()
	switch {
	case h.PageFetch != nil:
		return h.PageFetch(ctx, rawURL)
	case h.SiteReader != nil:
		return h.SiteReader.FetchSiteHome(ctx, rawURL, siteHomeMaxBytes)
	default:
		return readPublisherHome(ctx, rawURL)
	}
}

var siteReservedSuffixes = []string{
	"localhost", "local", "internal", "intranet", "lan", "home", "corp", "localdomain",
	"test", "invalid", "example", "onion", "arpa", "home.arpa",
}

// publicSiteHost accepts only a public DNS hostname: lowercase letters,
// digits and "-", labels of 1 to 63 characters that do not start or end with
// "-", at least one dot, at most 253 characters, a top-level label of letters
// (or xn-- punycode), and not an IP literal or a reserved local name.
func publicSiteHost(raw string) (string, bool) {
	host := strings.ToLower(raw)
	if host == "" || len(host) > 253 || net.ParseIP(strings.Trim(host, "[]")) != nil {
		return "", false
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return "", false
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", false
		}
		for i := 0; i < len(label); i++ {
			ch := label[i]
			if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-') {
				return "", false
			}
		}
	}
	tld := labels[len(labels)-1]
	if !siteTLDPattern.MatchString(tld) {
		return "", false
	}
	for _, reserved := range siteReservedSuffixes {
		if host == reserved || strings.HasSuffix(host, "."+reserved) {
			return "", false
		}
	}
	return host, true
}

var (
	siteTLDPattern     = regexp.MustCompile(`^([a-z]{2,63}|xn--[a-z0-9-]{2,59})$`)
	pageHeadingPattern = regexp.MustCompile(`(?is)<h([1-3])\b[^>]*>(.*?)</h[1-3]\s*>`)
	pageSeparators     = regexp.MustCompile(`\s+[-|–—]\s+|:|\|`)
)

// Seed weights, in the priority order of the sources.
const (
	seedKeywords    = 5
	seedDescription = 4
	seedTitle       = 3
	seedH1          = 2
	seedHeading     = 1
)

type pageSeed struct {
	text   string
	weight int
}

// categoriesFromPage suggests up to ten topic slugs from a homepage. Keywords
// meta items are kept as they are, first. Then descriptions, the title split
// at its separators, the h1, and h2/h3 headings give 1 to 3 word phrases
// without stopwords, ranked by how often and where they appear. The bare
// domain name is dropped. The order is deterministic.
func categoriesFromPage(body, host string) []string {
	if len(body) > siteHomeMaxBytes {
		body = body[:siteHomeMaxBytes]
	}
	var keywords []string
	var seeds []pageSeed
	addSeed := func(text string, weight int) {
		text = pageText(text)
		if text != "" {
			seeds = append(seeds, pageSeed{text: text, weight: weight})
		}
	}
	if match := pageTitlePattern.FindStringSubmatch(body); len(match) == 2 {
		addSeed(match[1], seedTitle)
	}
	for _, tag := range pageMetaPattern.FindAllString(body, 80) {
		name, content := metaNameContent(tag)
		switch strings.ToLower(name) {
		case "keywords":
			keywords = append(keywords, strings.Split(content, ",")...)
		case "description", "og:description", "twitter:description":
			addSeed(content, seedDescription)
		case "og:title", "title", "twitter:title":
			addSeed(content, seedTitle)
		}
	}
	headings := 0
	for _, match := range pageHeadingPattern.FindAllStringSubmatch(body, -1) {
		if headings == siteHeadingMax {
			break
		}
		headings++
		weight := seedHeading
		if match[1] == "1" {
			weight = seedH1
		}
		addSeed(match[2], weight)
	}

	out := make([]string, 0, siteCategoryMax)
	seen := map[string]bool{}
	brand := siteBrand(host)
	for _, keyword := range keywords {
		slug := topicSlug(keyword)
		if len(out) == siteCategoryMax {
			return out
		}
		if slug == "" || len(slug) > 64 || seen[slug] || !publisherCategoryPattern.MatchString(slug) || compactSlug(slug) == brand {
			continue
		}
		seen[slug] = true
		out = append(out, slug)
	}
	for _, phrase := range rankPhrases(seeds, brand) {
		if len(out) == siteCategoryMax {
			break
		}
		if seen[phrase] {
			continue
		}
		seen[phrase] = true
		out = append(out, phrase)
	}
	return out
}

// pageText strips tags, decodes entities (named and numeric), drops control
// characters, collapses spaces, and caps the length.
func pageText(raw string) string {
	text := html.UnescapeString(pageTagPattern.ReplaceAllString(raw, " "))
	text = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == utf8.RuneError {
			return ' '
		}
		return r
	}, text)
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) > siteSeedMaxRunes {
		text = string([]rune(text)[:siteSeedMaxRunes])
	}
	return text
}

func siteBrand(host string) string {
	host = strings.TrimPrefix(host, "www.")
	if dot := strings.Index(host, "."); dot > 0 {
		host = host[:dot]
	}
	return compactSlug(host)
}

func compactSlug(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] >= 'a' && s[i] <= 'z' || s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

type phraseStat struct {
	slug    string
	words   int
	sources map[int]bool
	weight  int
	best    int
	first   int
	whole   bool
}

// rankPhrases scores 1 to 3 word phrases. A phrase counts once per seed, with
// that seed's weight. A two word phrase is kept when it is a whole run of
// content words or appears in two seeds, a three word phrase only when it
// appears in two seeds; a single word inside a
// kept phrase that appears in no other seed is dropped.
func rankPhrases(seeds []pageSeed, brand string) []string {
	stats := map[string]*phraseStat{}
	order := 0
	seenSeed := map[string]bool{}
	for index, seed := range seeds {
		key := strings.ToLower(seed.text)
		if seenSeed[key] {
			continue
		}
		seenSeed[key] = true
		for _, segment := range pageSeparators.Split(seed.text, -1) {
			for _, run := range contentRuns(segment) {
				if compactSlug(strings.Join(run, "")) == brand {
					continue
				}
				for size := 1; size <= 3 && size <= len(run); size++ {
					for start := 0; start+size <= len(run); start++ {
						slug := strings.Join(run[start:start+size], "-")
						if len(slug) > 64 || !publisherCategoryPattern.MatchString(slug) || compactSlug(slug) == brand {
							continue
						}
						stat := stats[slug]
						if stat == nil {
							stat = &phraseStat{slug: slug, words: size, sources: map[int]bool{}, first: order, best: seed.weight}
							stats[slug] = stat
							order++
						}
						if !stat.sources[index] {
							stat.sources[index] = true
							stat.weight += seed.weight
						}
						if seed.weight > stat.best {
							stat.best = seed.weight
						}
						if size == len(run) {
							stat.whole = true
						}
					}
				}
			}
		}
	}
	kept := map[string]*phraseStat{}
	for slug, stat := range stats {
		if stat.words == 1 || stat.words == 2 && stat.whole || len(stat.sources) >= 2 {
			kept[slug] = stat
		}
	}
	list := make([]*phraseStat, 0, len(kept))
	for slug, stat := range kept {
		subsumed := false
		for other, longer := range kept {
			if longer.words > stat.words && len(longer.sources) == len(stat.sources) && strings.Contains("-"+other+"-", "-"+slug+"-") {
				subsumed = true
				break
			}
		}
		if !subsumed {
			list = append(list, stat)
		}
	}
	score := func(s *phraseStat) int {
		switch {
		case s.words > 1:
			return s.weight * 3
		default:
			return s.weight * 2
		}
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if score(a) != score(b) {
			return score(a) > score(b)
		}
		if a.best != b.best {
			return a.best > b.best
		}
		if a.words != b.words {
			return a.words > b.words
		}
		if a.first != b.first {
			return a.first < b.first
		}
		return a.slug < b.slug
	})
	out := make([]string, 0, len(list))
	for _, stat := range list {
		out = append(out, stat.slug)
	}
	return out
}

// contentRuns splits text into runs of content words: lowercase ASCII words
// (common accents folded) with stopwords, single letters and bare numbers
// as the breaks between runs.
func contentRuns(text string) [][]string {
	var runs [][]string
	var run []string
	flush := func() {
		if len(run) > 0 {
			runs = append(runs, run)
			run = nil
		}
	}
	for _, word := range pageWords(text) {
		if len(word) < 2 || pageStopwords[word] || strings.Trim(word, "0123456789") == "" {
			flush()
			continue
		}
		run = append(run, word)
	}
	flush()
	return runs
}

func pageWords(text string) []string {
	var words []string
	var b strings.Builder
	runes := []rune(strings.ToLower(text))
	for i, r := range runes {
		if folded, ok := pageFold[r]; ok {
			r = folded
		}
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case (r == '-' || r == '.') && b.Len() > 0 && i+1 < len(runes) && pageWordRune(runes[i+1]):
			b.WriteRune(r)
		default:
			if b.Len() > 0 {
				words = append(words, b.String())
				b.Reset()
			}
		}
	}
	if b.Len() > 0 {
		words = append(words, b.String())
	}
	return words
}

func pageWordRune(r rune) bool {
	if folded, ok := pageFold[r]; ok {
		r = folded
	}
	return r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
}

var pageFold = map[rune]rune{
	'à': 'a', 'á': 'a', 'â': 'a', 'ä': 'a', 'ã': 'a', 'å': 'a',
	'è': 'e', 'é': 'e', 'ê': 'e', 'ë': 'e',
	'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i',
	'ò': 'o', 'ó': 'o', 'ô': 'o', 'ö': 'o', 'õ': 'o',
	'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u',
	'ç': 'c', 'ñ': 'n',
}

var pageStopwords = func() map[string]bool {
	words := strings.Fields(`
a an and are as at be been but by can do does for from has have how i if in into is it its
me more my no not of on or our out so than that the their them then there these they this
to up us was we what when where which who why will with without you your about all also any
just new now only over some such very get got here latest home page welcome
il lo la i gli le un uno una di da in con su per tra fra e ed o od ma se che chi cui non
del dello della dei degli delle al allo alla agli alle dal dallo dalla dai dagli dalle
nel nello nella nei negli nelle sul sullo sulla sui sugli sulle col coi
l d un dell all nell sull dall quest quell c s m t v n
come cosa cose sono sei siamo siete era erano essere ho hai ha abbiamo avete hanno
fa fanno fare faccio questo questa questi queste quello quella quelli quelle quale quali
mio mia miei mie tuo tua suo sua nostro nostra loro piu meno molto molti molte tutto tutti
tutte anche ancora gia poi qui qua li la dove quando perche senza sopra sotto dopo prima
ogni altro altra altri altre nostri vostri ecco cosi oppure pero
`)
	set := make(map[string]bool, len(words))
	for _, word := range words {
		set[word] = true
	}
	return set
}()
