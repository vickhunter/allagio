package handlers

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/preview"

	"github.com/gin-gonic/gin"
)

func TestPreviewXCardImageTextAndSourceDown(t *testing.T) {
	ginMode(t)
	imageFixture := readXCardFixture(t, "x_card_image.json")
	textFixture := readXCardFixture(t, "x_card_text.json")
	oembed := readPreviewFixture(t)

	imagePage := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Host == "publish.twitter.com":
			http.Redirect(w, r, "https://publish.x.com/oembed?"+r.URL.RawQuery, http.StatusMovedPermanently)
		case r.Host == "publish.x.com":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(oembed)
		case r.Host == "cdn.syndication.twimg.com" && r.URL.Query().Get("id") == "2120200364754432397":
			if r.URL.Query().Get("token") != "55tfltnm" {
				t.Errorf("token = %s", r.URL.Query().Get("token"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(imageFixture)
		case r.Host == "cdn.syndication.twimg.com" && r.URL.Query().Get("id") == "20":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(textFixture)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(imagePage.Close)
	h := &PreviewHandler{Limiter: NewIPRateLimiter(20, time.Minute), Fetch: pinnedPreviewFetcher(imagePage, true)}
	router := newPreviewRouter(h)

	withImage := postPreview(t, router, `{"url":"https://x.com/VictorMotricala/status/2120200364754432397"}`, "203.0.113.70:1")
	imageBody := decodePreview(t, withImage)
	author, _ := imageBody["card_author"].(map[string]any)
	media, _ := imageBody["media"].([]any)
	if withImage.Code != http.StatusOK || imageBody["author"] != "jack" || imageBody["card_source"] != "syndication" || author["handle"] != "VictorMotricala" || author["name"] != "Victor Motricala" {
		t.Fatalf("image card = %s", withImage.Body.String())
	}
	avatar, _ := author["avatar_url"].(string)
	if !strings.HasPrefix(avatar, "/api/preview/img?u=") || !strings.Contains(avatar, "pbs.twimg.com") {
		t.Fatalf("avatar = %s", avatar)
	}
	if len(media) != 1 {
		t.Fatalf("media = %#v", imageBody["media"])
	}
	item, _ := media[0].(map[string]any)
	photo, _ := item["url"].(string)
	if item["type"] != "image" || !strings.HasPrefix(photo, "/api/preview/img?u=") || item["width"] != float64(1080) || item["height"] != float64(1920) {
		t.Fatalf("media item = %#v", item)
	}
	if imageBody["post_url"] != "https://x.com/VictorMotricala/status/2120200364754432397" {
		t.Fatalf("post_url = %#v", imageBody["post_url"])
	}
	if imageBody["image_url"] != photo && imageBody["image"] != imageBody["image_url"] {
		// oEmbed still supplies its own thumbnail when one is present.
		if imageBody["image_url"] != "https://pbs.twimg.com/media/example.jpg" || imageBody["image"] != imageBody["image_url"] {
			t.Fatalf("image_url = %#v", imageBody["image_url"])
		}
	}

	textOnly := postPreview(t, router, `{"url":"https://x.com/jack/status/20"}`, "203.0.113.70:2")
	textBody := decodePreview(t, textOnly)
	textAuthor, _ := textBody["card_author"].(map[string]any)
	textMedia, _ := textBody["media"].([]any)
	if textOnly.Code != http.StatusOK || textBody["card_source"] != "syndication" || textAuthor["handle"] != "jack" || len(textMedia) != 0 || textBody["post_url"] != "https://x.com/jack/status/20" {
		t.Fatalf("text card = %s", textOnly.Body.String())
	}

	down := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "publish.twitter.com":
			http.Redirect(w, r, "https://publish.x.com/oembed?"+r.URL.RawQuery, http.StatusMovedPermanently)
		case "publish.x.com":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(oembed)
		default:
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Second):
			}
		}
	}))
	t.Cleanup(down.Close)
	slow := &PreviewHandler{Limiter: NewIPRateLimiter(10, time.Minute), Fetch: pinnedPreviewFetcher(down, true)}
	started := time.Now()
	hung := postPreview(t, newPreviewRouter(slow), `{"url":"https://x.com/jack/status/20"}`, "203.0.113.70:3")
	elapsed := time.Since(started)
	hungBody := decodePreview(t, hung)
	hungMedia, _ := hungBody["media"].([]any)
	hungMetrics, _ := hungBody["metrics"].(map[string]any)
	if hung.Code != http.StatusOK || hungBody["card_author"] != nil || hungBody["post_url"] != nil || hungBody["created_at"] != nil || hungBody["card_source"] != "none" || len(hungMedia) != 0 || hungMetrics["replies"] != nil || hungMetrics["reposts"] != nil || hungMetrics["likes"] != nil || hungMetrics["views"] != nil {
		t.Fatalf("source down = %s", hung.Body.String())
	}
	if elapsed >= 3*time.Second {
		t.Fatalf("source down took %s", elapsed)
	}
	if hungBody["author"] != "jack" || hungBody["channel"] != "x" {
		t.Fatalf("oEmbed fields = %s", hung.Body.String())
	}
}

func TestPreviewXCardUsesOGImageWhenSyndicationIsDown(t *testing.T) {
	ginMode(t)
	oembed := readPreviewFixture(t)
	page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Host == "publish.twitter.com":
			http.Redirect(w, r, "https://publish.x.com/oembed?"+r.URL.RawQuery, http.StatusMovedPermanently)
		case r.Host == "publish.x.com":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(oembed)
		case r.Host == "x.com":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<html><head><meta property="og:image" content="https://pbs.twimg.com/media/og-only.jpg"><meta name="twitter:creator" content="@VictorMotricala"></head><body>post</body></html>`)
		default:
			http.Error(w, "down", http.StatusBadGateway)
		}
	}))
	t.Cleanup(page.Close)
	h := &PreviewHandler{Limiter: NewIPRateLimiter(10, time.Minute), Fetch: pinnedPreviewFetcher(page, true)}
	rec := postPreview(t, newPreviewRouter(h), `{"url":"https://x.com/VictorMotricala/status/2120200364754432397"}`, "203.0.113.71:1")
	body := decodePreview(t, rec)
	author, _ := body["card_author"].(map[string]any)
	media, _ := body["media"].([]any)
	if rec.Code != http.StatusOK || body["card_source"] != "og" || author["handle"] != "VictorMotricala" || len(media) != 1 {
		t.Fatalf("og card = %s", rec.Body.String())
	}
	item := media[0].(map[string]any)
	if item["width"] != nil || item["height"] != nil || item["type"] != "image" {
		t.Fatalf("og media = %#v", item)
	}
}

func TestPreviewImageProxyRefusesOtherHosts(t *testing.T) {
	ginMode(t)
	lookups := 0
	fetch := preview.Fetcher{
		LookupIP: func(context.Context, string) ([]net.IP, error) {
			lookups++
			t.Fatal("a refused image host was resolved")
			return nil, io.ErrUnexpectedEOF
		},
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("a refused image host was dialed")
			return nil, io.ErrUnexpectedEOF
		},
	}
	h := &PreviewHandler{Fetch: fetch}
	router := gin.New()
	router.GET("/api/preview/img", h.Image)
	for _, raw := range []string{
		"/api/preview/img?u=" + "https://evil.example/a.jpg",
		"/api/preview/img?u=" + "https://pbs.twimg.com.evil.com/a.jpg",
		"/api/preview/img?u=" + "http://pbs.twimg.com/a.jpg",
		"/api/preview/img?u=" + "https://127.0.0.1/a.jpg",
		"/api/preview/img?u=" + url.QueryEscape("https://ext_tw_video_thumb/x.jpg"),
		"/api/preview/img?u=" + url.QueryEscape("https://example.com/a.jpg"),
		"/api/preview/img?u=" + url.QueryEscape("https://twimg.com/a.jpg"),
		"/api/preview/img?u=" + url.QueryEscape("https://not-abs.twimg.com/a.jpg"),
		"/api/preview/img",
	} {
		req := httptest.NewRequest(http.MethodGet, raw, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusBadRequest || body["code"] != "image_host" {
			t.Fatalf("%s: %d %s", raw, rec.Code, rec.Body.String())
		}
	}
	if lookups != 0 {
		t.Fatalf("lookups = %d", lookups)
	}

	blocked := preview.Fetcher{
		LookupIP: func(context.Context, string) ([]net.IP, error) {
			return []net.IP{net.ParseIP("127.0.0.1")}, nil
		},
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			t.Fatal("a private image address was dialed")
			return nil, io.ErrUnexpectedEOF
		},
	}
	private := &PreviewHandler{Fetch: blocked}
	privateRouter := gin.New()
	privateRouter.GET("/api/preview/img", private.Image)
	req := httptest.NewRequest(http.MethodGet, "/api/preview/img?u=https://pbs.twimg.com/media/a.jpg", nil)
	rec := httptest.NewRecorder()
	privateRouter.ServeHTTP(rec, req)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusBadRequest || body["code"] != "blocked_url" {
		t.Fatalf("private = %d %s", rec.Code, rec.Body.String())
	}
}

func TestPreviewImageProxyReturnsAllowlistedBytes(t *testing.T) {
	ginMode(t)
	var hosts []string
	page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hosts = append(hosts, r.Host+r.URL.Path)
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "https://evil.example/stolen.jpg", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("jpeg-bytes"))
	}))
	t.Cleanup(page.Close)
	fetch := preview.Fetcher{
		LookupIP: func(_ context.Context, host string) ([]net.IP, error) {
			if host != "pbs.twimg.com" && host != "abs.twimg.com" {
				t.Fatalf("resolved %s", host)
			}
			return []net.IP{net.ParseIP("203.0.113.10")}, nil
		},
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
				return nil, io.ErrUnexpectedEOF
			}
			return (&net.Dialer{}).DialContext(ctx, network, page.Listener.Addr().String())
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	h := &PreviewHandler{Fetch: fetch}
	router := gin.New()
	router.GET("/api/preview/img", h.Image)

	ok := httptest.NewRequest(http.MethodGet, "/api/preview/img?u=https://pbs.twimg.com/media/unique-a.jpg", nil)
	okRec := httptest.NewRecorder()
	router.ServeHTTP(okRec, ok)
	if okRec.Code != http.StatusOK || okRec.Body.String() != "jpeg-bytes" || !strings.Contains(okRec.Header().Get("Content-Type"), "image/jpeg") {
		t.Fatalf("proxy = %d %q %q", okRec.Code, okRec.Header().Get("Content-Type"), okRec.Body.String())
	}
	again := httptest.NewRequest(http.MethodGet, "/api/preview/img?u=https://pbs.twimg.com/media/unique-a.jpg", nil)
	againRec := httptest.NewRecorder()
	router.ServeHTTP(againRec, again)
	if againRec.Code != http.StatusOK || againRec.Body.String() != "jpeg-bytes" || len(hosts) != 1 {
		t.Fatalf("cache missed: status %d hosts %v", againRec.Code, hosts)
	}

	redir := httptest.NewRequest(http.MethodGet, "/api/preview/img?u=https://pbs.twimg.com/redirect", nil)
	redirRec := httptest.NewRecorder()
	router.ServeHTTP(redirRec, redir)
	var body map[string]any
	if err := json.Unmarshal(redirRec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if redirRec.Code != http.StatusBadRequest || body["code"] != "image_host" {
		t.Fatalf("redirect = %d %s", redirRec.Code, redirRec.Body.String())
	}
}

func TestPreviewMediaURLKeepsTwimgHost(t *testing.T) {
	ginMode(t)
	oembed := readPreviewFixture(t)
	video := readXCardFixture(t, "x_card_image.json")
	photo := readXCardFixture(t, "x_card_photo.json")
	page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Host == "publish.twitter.com":
			http.Redirect(w, r, "https://publish.x.com/oembed?"+r.URL.RawQuery, http.StatusMovedPermanently)
		case r.Host == "publish.x.com":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(oembed)
		case r.Host == "cdn.syndication.twimg.com" && r.URL.Query().Get("id") == "2120200364754432397":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(video)
		case r.Host == "cdn.syndication.twimg.com" && r.URL.Query().Get("id") == "21":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(photo)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(page.Close)
	h := &PreviewHandler{Limiter: NewIPRateLimiter(10, time.Minute), Fetch: pinnedPreviewFetcher(page, true)}
	router := newPreviewRouter(h)

	cases := []struct {
		post string
		want string
	}{
		{"https://x.com/VictorMotricala/status/2120200364754432397", "https://pbs.twimg.com/ext_tw_video_thumb/2120200300304699392/pu/img/5QDijbX2JDzqi9cU.jpg"},
		{"https://x.com/VictorMotricala/status/21", "https://pbs.twimg.com/media/photo-example.jpg"},
	}
	for _, tc := range cases {
		rec := postPreview(t, router, `{"url":"`+tc.post+`"}`, "203.0.113.73:1")
		body := decodePreview(t, rec)
		media, _ := body["media"].([]any)
		if rec.Code != http.StatusOK || len(media) != 1 {
			t.Fatalf("%s media = %s", tc.post, rec.Body.String())
		}
		item := media[0].(map[string]any)
		got := proxyImageTarget(t, item["url"].(string))
		if got.String() != tc.want || got.Hostname() != "pbs.twimg.com" {
			t.Fatalf("%s u = %s", tc.post, got.String())
		}
	}
}

func proxyImageTarget(t *testing.T, proxyPath string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(proxyPath)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Path != "/api/preview/img" {
		t.Fatalf("proxy path = %s", parsed.Path)
	}
	img, err := url.Parse(parsed.Query().Get("u"))
	if err != nil || img.Hostname() == "" {
		t.Fatalf("u = %q", parsed.Query().Get("u"))
	}
	return img
}

func TestPreviewLiveXCard(t *testing.T) {
	if os.Getenv("AFFILIO_LIVE_X_CARD") != "1" {
		t.Skip("set AFFILIO_LIVE_X_CARD=1 to fetch a real public X post card")
	}
	ginMode(t)
	h := &PreviewHandler{Limiter: NewIPRateLimiter(5, time.Minute), Fetch: preview.Fetcher{}}
	rec := postPreview(t, newPreviewRouter(h), `{"url":"https://x.com/VictorMotricala/status/2120200364754432397"}`, "203.0.113.72:1")
	body := decodePreview(t, rec)
	author, _ := body["card_author"].(map[string]any)
	media, _ := body["media"].([]any)
	avatar, _ := author["avatar_url"].(string)
	if rec.Code != http.StatusOK || author["handle"] != "VictorMotricala" || !strings.HasPrefix(avatar, "/api/preview/img?u=") || len(media) == 0 || body["card_source"] == "none" {
		t.Fatalf("live card = %s", rec.Body.String())
	}
	first, _ := media[0].(map[string]any)
	photo, _ := first["url"].(string)
	engine := gin.New()
	engine.GET("/api/preview/img", h.Image)
	for _, path := range []string{avatar, photo} {
		imgReq := httptest.NewRequest(http.MethodGet, path, nil)
		imgRec := httptest.NewRecorder()
		engine.ServeHTTP(imgRec, imgReq)
		if imgRec.Code != http.StatusOK || !strings.HasPrefix(imgRec.Header().Get("Content-Type"), "image/") {
			t.Fatalf("proxy %s -> %d %s", path, imgRec.Code, imgRec.Header().Get("Content-Type"))
		}
	}
	t.Log(rec.Body.String())
}

func TestSyndicationFailStill200CardSourceNone(t *testing.T) {
	t.Run("syndication fail still 200, card_source none", func(t *testing.T) {
		ginMode(t)
		textFixture := readXCardFixture(t, "x_card_text.json")
		oembed := readPreviewFixture(t)
		var calls int
		page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Host == "publish.twitter.com":
				http.Redirect(w, r, "https://publish.x.com/oembed?"+r.URL.RawQuery, http.StatusMovedPermanently)
			case r.Host == "publish.x.com":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(oembed)
			case r.Host == "cdn.syndication.twimg.com":
				calls++
				// One in five syndication reads fails. The page has no og:image,
				// so the card stays none instead of inventing a photo.
				if calls%5 == 1 {
					http.Error(w, "syndication down", http.StatusBadGateway)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(textFixture)
			case r.Host == "x.com":
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				_, _ = io.WriteString(w, `<html><body>just setting up my twttr</body></html>`)
			default:
				http.NotFound(w, r)
			}
		}))
		t.Cleanup(page.Close)
		h := &PreviewHandler{Limiter: NewIPRateLimiter(20, time.Minute), Fetch: pinnedPreviewFetcher(page, true)}
		router := newPreviewRouter(h)
		failed := 0
		for i := 0; i < 10; i++ {
			rec := postPreview(t, router, `{"url":"https://x.com/jack/status/20"}`, "203.0.113.80:"+strconv.Itoa(i))
			body := decodePreview(t, rec)
			if rec.Code != http.StatusOK {
				t.Fatalf("preview %d: %d %s", i, rec.Code, rec.Body.String())
			}
			text, _ := body["text"].(string)
			if !strings.Contains(text, "just setting up my twttr") || body["author"] != "jack" || body["offer"] != nil || strings.Contains(text, "could not be read") {
				t.Fatalf("honest copy %d = %s", i, rec.Body.String())
			}
			media, _ := body["media"].([]any)
			if body["card_source"] == "none" {
				failed++
				if body["card_author"] != nil || len(media) != 0 || body["post_url"] != nil {
					t.Fatalf("none card invented fields %d = %s", i, rec.Body.String())
				}
				continue
			}
			author, _ := body["card_author"].(map[string]any)
			if body["card_source"] != "syndication" || author["handle"] != "jack" {
				t.Fatalf("syndication card %d = %s", i, rec.Body.String())
			}
		}
		if failed != 2 {
			t.Fatalf("20%% of 10 reads failed, got %d (syndication calls %d)", failed, calls)
		}
	})
}

func readXCardFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile("../preview/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func decodePreview(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	return body
}
