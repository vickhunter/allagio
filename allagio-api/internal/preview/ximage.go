package preview

import (
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const imageCacheTTL = 45 * time.Second

// ErrImageHost is a preview image URL whose host is not on the allowlist.
var ErrImageHost = errors.New("image host")

type imageCacheEntry struct {
	body    []byte
	ctype   string
	expires time.Time
}

type imageCache struct {
	mu    sync.Mutex
	items map[string]imageCacheEntry
}

var liveImageCache = &imageCache{items: map[string]imageCacheEntry{}}

func (c *imageCache) get(key string, now time.Time) ([]byte, string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.items[key]
	if !ok || !now.Before(item.expires) {
		if ok {
			delete(c.items, key)
		}
		return nil, "", false
	}
	return append([]byte(nil), item.body...), item.ctype, true
}

func (c *imageCache) set(key string, body []byte, ctype string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.items) >= 16 {
		for stored, item := range c.items {
			if !now.Before(item.expires) {
				delete(c.items, stored)
			}
		}
	}
	if len(c.items) >= 16 {
		for stored := range c.items {
			delete(c.items, stored)
			break
		}
	}
	c.items[key] = imageCacheEntry{body: append([]byte(nil), body...), ctype: ctype, expires: now.Add(imageCacheTTL)}
}

// FetchPreviewImage downloads one preview image. A static allowlist host
// (pbs.twimg.com, abs.twimg.com, i.ytimg.com) needs no page. Any other https
// image is fetched only when pageURL is an https page on that same host.
// Redirects that leave the allowed host are refused. The body is at most
// 2 MiB and the content type must be an image other than SVG.
func (f Fetcher) FetchPreviewImage(ctx context.Context, rawURL, pageURL string) ([]byte, string, error) {
	if _, err := allowlistedImage(rawURL); err == nil {
		return f.FetchAllowlistedImage(ctx, rawURL)
	}
	if !sameHostImageURL(rawURL, pageURL) {
		return nil, "", ErrImageHost
	}
	return f.fetchSameHostImage(ctx, rawURL)
}

// FetchAllowlistedImage downloads one https image from pbs.twimg.com,
// abs.twimg.com, or i.ytimg.com. Redirects that leave that allowlist are
// refused. The body is at most 2 MiB and the content type must be an image
// other than SVG. Successful responses are cached. The URL is not logged.
func (f Fetcher) FetchAllowlistedImage(ctx context.Context, rawURL string) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	parsed, err := allowlistedImage(rawURL)
	if err != nil {
		return nil, "", err
	}
	key := parsed.String()
	if body, ctype, ok := liveImageCache.get(key, time.Now()); ok {
		return body, ctype, nil
	}
	pins := &pinSet{hosts: map[string]net.IP{}}
	body, ctype, err := f.getAllowlisted(ctx, pins, parsed.String())
	if err != nil {
		return nil, "", err
	}
	liveImageCache.set(key, body, ctype, time.Now())
	return body, ctype, nil
}

func (f Fetcher) getPublic(ctx context.Context, rawURL, accept string) (int, string, []byte, error) {
	pins := &pinSet{hosts: map[string]net.IP{}}
	if err := f.admit(ctx, pins, rawURL); err != nil {
		return 0, "", nil, err
	}
	client := f.client(pins)
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, "", nil, ErrInvalidURL
	}
	req.Header.Set("User-Agent", "Allagio-Preview/1.0")
	req.Header.Set("Accept", accept)
	resp, err := client.Do(req)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
			resp.Body.Close()
		}
		return 0, "", nil, classify(err)
	}
	defer resp.Body.Close()
	if resp.ContentLength > maxBody {
		return resp.StatusCode, "", nil, ErrFetch
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return resp.StatusCode, "", nil, ErrFetch
	}
	return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
}

func (f Fetcher) getAllowlisted(ctx context.Context, pins *pinSet, rawURL string) ([]byte, string, error) {
	if err := f.admit(ctx, pins, rawURL); err != nil {
		return nil, "", err
	}
	client := f.imageClient(pins)
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", ErrInvalidURL
	}
	req.Header.Set("User-Agent", "Allagio-Preview/1.0")
	req.Header.Set("Accept", "image/jpeg,image/png,image/webp,image/gif")
	resp, err := client.Do(req)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
			resp.Body.Close()
		}
		if errors.Is(err, ErrImageHost) || errors.Is(err, ErrBlocked) || errors.Is(err, ErrInvalidURL) {
			return nil, "", err
		}
		return nil, "", ErrFetch
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", ErrFetch
	}
	if !imageContent(resp.Header.Get("Content-Type")) {
		return nil, "", ErrFetch
	}
	if resp.ContentLength > maxBody {
		return nil, "", ErrFetch
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(body) > maxBody || len(body) == 0 {
		return nil, "", ErrFetch
	}
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil {
		return nil, "", ErrFetch
	}
	return body, media, nil
}

func (f Fetcher) fetchSameHostImage(ctx context.Context, rawURL string) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	parsed, err := allowlistedOrSameHost(rawURL)
	if err != nil {
		return nil, "", err
	}
	host := canonicalImageHost(parsed.Hostname())
	key := parsed.String()
	if body, ctype, ok := liveImageCache.get(key, time.Now()); ok {
		return body, ctype, nil
	}
	pins := &pinSet{hosts: map[string]net.IP{}}
	if err = f.admit(ctx, pins, parsed.String()); err != nil {
		return nil, "", err
	}
	client := f.client(pins)
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects+1 {
			return ErrFetch
		}
		if !strings.EqualFold(req.URL.Scheme, "https") || canonicalImageHost(req.URL.Hostname()) != host {
			return ErrImageHost
		}
		return f.admit(req.Context(), pins, req.URL.String())
	}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, "", ErrInvalidURL
	}
	req.Header.Set("User-Agent", "Allagio-Preview/1.0")
	req.Header.Set("Accept", "image/jpeg,image/png,image/webp,image/gif")
	resp, err := client.Do(req)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
			resp.Body.Close()
		}
		if errors.Is(err, ErrImageHost) || errors.Is(err, ErrBlocked) || errors.Is(err, ErrInvalidURL) {
			return nil, "", err
		}
		return nil, "", ErrFetch
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || !imageContent(resp.Header.Get("Content-Type")) {
		return nil, "", ErrFetch
	}
	if resp.ContentLength > maxBody {
		return nil, "", ErrFetch
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(body) > maxBody || len(body) == 0 {
		return nil, "", ErrFetch
	}
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil {
		return nil, "", ErrFetch
	}
	liveImageCache.set(key, body, media, time.Now())
	return body, media, nil
}

func allowlistedOrSameHost(raw string) (*url.URL, error) {
	parsed, err := parseFetchURL(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") {
		return nil, ErrImageHost
	}
	host := canonicalImageHost(parsed.Hostname())
	if host == "" || ipLiteralHost(host) || localhostImageName(host) {
		return nil, ErrImageHost
	}
	parsed.Fragment = ""
	return parsed, nil
}

func (f Fetcher) imageClient(pins *pinSet) *http.Client {
	client := f.client(pins)
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects+1 {
			return ErrFetch
		}
		if !allowlistedImageURL(req.URL.String()) {
			return ErrImageHost
		}
		return f.admit(req.Context(), pins, req.URL.String())
	}
	return client
}

func allowlistedImage(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrImageHost
	}
	parsed, err := parseFetchURL(raw)
	if err != nil {
		return nil, ErrImageHost
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return nil, ErrImageHost
	}
	if !allowlistedImageHost(parsed.Hostname()) {
		return nil, ErrImageHost
	}
	parsed.Fragment = ""
	return parsed, nil
}

func allowlistedImageURL(raw string) bool {
	_, err := allowlistedImage(raw)
	return err == nil
}

// AllowlistedImageURL reports an https image on pbs.twimg.com, abs.twimg.com,
// or i.ytimg.com.
func AllowlistedImageURL(raw string) bool {
	return allowlistedImageURL(raw)
}

func allowlistedImageHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	return host == "pbs.twimg.com" || host == "abs.twimg.com" || host == "i.ytimg.com"
}

func imageContent(header string) bool {
	media, _, err := mime.ParseMediaType(header)
	if err != nil {
		return false
	}
	media = strings.ToLower(media)
	if media == "image/svg+xml" {
		return false
	}
	return strings.HasPrefix(media, "image/")
}
