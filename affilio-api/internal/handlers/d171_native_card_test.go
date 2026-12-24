package handlers

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/preview"

	"github.com/gin-gonic/gin"
)

func TestNativeCardChannels(t *testing.T) {
	ginMode(t)
	oembed := readPreviewFixture(t)
	fable := []byte(`{"__typename":"Tweet","created_at":"2026-11-10T17:02:13.000Z","favorite_count":1,"conversation_count":1,"video":{"viewCount":0,"poster":"https://pbs.twimg.com/ext_tw_video_thumb/fable.jpg","durationMs":55509},"user":{"name":"Victor Motricala","screen_name":"VictorMotricala","profile_image_url_https":"https://pbs.twimg.com/profile_images/a.jpg","verified":false,"is_blue_verified":true},"mediaDetails":[{"type":"video","media_url_https":"https://pbs.twimg.com/ext_tw_video_thumb/fable.jpg","original_info":{"width":1080,"height":1920},"video_info":{"duration_millis":55509}}]}`)
	missing := []byte(`{"__typename":"Tweet","user":{"name":"jack","screen_name":"jack","profile_image_url_https":"https://pbs.twimg.com/profile_images/jack.jpg"}}`)
	zero := []byte(`{"__typename":"Tweet","favorite_count":0,"user":{"name":"Ada","screen_name":"ada","verified":false,"is_blue_verified":false}}`)

	t.Run("x", func(t *testing.T) {
		page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Host == "publish.twitter.com":
				http.Redirect(w, r, "https://publish.x.com/oembed?"+r.URL.RawQuery, http.StatusMovedPermanently)
			case r.Host == "publish.x.com":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(oembed)
			case r.Host == "cdn.syndication.twimg.com" && r.URL.Query().Get("id") == "2120200364754432397":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(fable)
			default:
				http.NotFound(w, r)
			}
		}))
		t.Cleanup(page.Close)
		h := &PreviewHandler{Limiter: NewIPRateLimiter(20, time.Minute), Fetch: pinnedPreviewFetcher(page, true)}
		rec := postPreview(t, newPreviewRouter(h), `{"url":"https://x.com/VictorMotricala/status/2120200364754432397"}`, "203.0.113.81:1")
		body := decodePreview(t, rec)
		author, _ := body["card_author"].(map[string]any)
		media, _ := body["media"].([]any)
		metrics, _ := body["metrics"].(map[string]any)
		if rec.Code != http.StatusOK || body["created_at"] != "2026-11-10T17:02:13Z" || author["verified"] != true || len(media) != 1 {
			t.Fatalf("x = %s", rec.Body.String())
		}
		item := media[0].(map[string]any)
		if item["type"] != "image" || item["kind"] != "video" || item["duration_s"] != float64(55) {
			t.Fatalf("media = %#v", item)
		}
		if metrics["replies"] != float64(1) || metrics["likes"] != float64(1) || metrics["reposts"] != nil || metrics["views"] != nil {
			t.Fatalf("metrics = %#v", metrics)
		}
	})

	t.Run("youtube", func(t *testing.T) {
		page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/oembed" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"title":"Rick Astley - Never Gonna Give You Up","author_name":"Rick Astley","thumbnail_url":"https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg"}`)
				return
			}
			if r.URL.Query().Get("v") == "withduration" {
				w.Header().Set("Content-Type", "text/html")
				_, _ = io.WriteString(w, `<html><head><meta property="og:video:duration" content="90"></head></html>`)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><head><meta itemprop="duration" content="PT3M34S"><script>"lengthSeconds":"213"</script></head></html>`)
		}))
		t.Cleanup(page.Close)
		h := &PreviewHandler{Limiter: NewIPRateLimiter(20, time.Minute), Fetch: pinnedPreviewFetcher(page, true)}
		router := newPreviewRouter(h)
		with := decodePreview(t, postPreview(t, router, `{"url":"https://www.youtube.com/watch?v=withduration"}`, "203.0.113.81:2"))
		video, _ := with["video"].(map[string]any)
		thumb, _ := video["thumbnail_url"].(string)
		if with["channel"] != "youtube" || video["title"] != "Rick Astley - Never Gonna Give You Up" || video["channel_name"] != "Rick Astley" || video["kind"] != "video" || video["duration_s"] != float64(90) || !strings.HasPrefix(thumb, "/api/preview/img?u=") || !strings.Contains(thumb, "i.ytimg.com") {
			t.Fatalf("youtube = %#v", with)
		}
		if with["image_url"] != "https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg" {
			t.Fatalf("image_url = %#v", with["image_url"])
		}
		without := decodePreview(t, postPreview(t, router, `{"url":"https://www.youtube.com/watch?v=noduration"}`, "203.0.113.81:3"))
		plain, _ := without["video"].(map[string]any)
		if plain["duration_s"] != nil || plain["title"] != "Rick Astley - Never Gonna Give You Up" {
			t.Fatalf("duration invented = %#v", plain)
		}

		hung := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/oembed" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"title":"Rick Astley - Never Gonna Give You Up","author_name":"Rick Astley","thumbnail_url":"https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg"}`)
				return
			}
			select {
			case <-r.Context().Done():
			case <-time.After(10 * time.Second):
			}
		}))
		t.Cleanup(hung.Close)
		slow := &PreviewHandler{Limiter: NewIPRateLimiter(10, time.Minute), Fetch: pinnedPreviewFetcher(hung, true)}
		started := time.Now()
		late := decodePreview(t, postPreview(t, newPreviewRouter(slow), `{"url":"https://www.youtube.com/watch?v=dQw4w9WgXcQ"}`, "203.0.113.81:4"))
		if time.Since(started) >= 3*time.Second {
			t.Fatalf("youtube hang took %s", time.Since(started))
		}
		lateVideo, _ := late["video"].(map[string]any)
		if late["channel"] != "youtube" || lateVideo["title"] != "Rick Astley - Never Gonna Give You Up" || lateVideo["duration_s"] != nil {
			t.Fatalf("hung youtube = %#v", late)
		}
	})

	t.Run("blog", func(t *testing.T) {
		page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			image := "https://www.victormotricala.it/wp-content/uploads/pic.webp"
			if strings.HasSuffix(r.URL.Path, "/foreign") {
				image = "https://cdn.example/pic.jpg"
			}
			_, _ = io.WriteString(w, `<html><head><meta property="og:type" content="article"><meta property="og:site_name" content="Victor Motricala"><meta property="og:title" content="MCP server"><meta property="og:image" content="`+image+`"><meta property="article:published_time" content="2026-11-10T12:11:03+01:00"></head><body><article><p>Hello</p></article></body></html>`)
		}))
		t.Cleanup(page.Close)
		h := &PreviewHandler{Limiter: NewIPRateLimiter(20, time.Minute), Fetch: pinnedPreviewFetcher(page, true)}
		router := newPreviewRouter(h)
		same := decodePreview(t, postPreview(t, router, `{"url":"https://www.victormotricala.it/ai/mcp-server"}`, "203.0.113.81:5"))
		article, _ := same["article"].(map[string]any)
		image, _ := article["image_url"].(string)
		if same["channel"] != "blog" || article["site_name"] != "Victor Motricala" || article["title"] != "MCP server" || article["published_time"] != "2026-11-10T11:11:03Z" || same["created_at"] != "2026-11-10T11:11:03Z" || !strings.Contains(image, "/api/preview/img?u=") || !strings.Contains(image, "page=") {
			t.Fatalf("blog = %#v", same)
		}
		if same["image_url"] != "https://www.victormotricala.it/wp-content/uploads/pic.webp" {
			t.Fatalf("image_url = %#v", same["image_url"])
		}
		foreign := decodePreview(t, postPreview(t, router, `{"url":"https://www.victormotricala.it/ai/foreign"}`, "203.0.113.81:6"))
		other, _ := foreign["article"].(map[string]any)
		if other["image_url"] != nil || foreign["image_url"] != "https://cdn.example/pic.jpg" || other["published_time"] != "2026-11-10T11:11:03Z" {
			t.Fatalf("foreign image = %#v image_url %#v", other, foreign["image_url"])
		}
	})

	t.Run("blog page with no published time returns created_at null", func(t *testing.T) {
		page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<html><head><meta property="og:type" content="article"><meta property="og:site_name" content="Notes"><meta property="og:title" content="Untitled"></head><body><article><p>Hello</p></article></body></html>`)
		}))
		t.Cleanup(page.Close)
		h := &PreviewHandler{Limiter: NewIPRateLimiter(20, time.Minute), Fetch: pinnedPreviewFetcher(page, true)}
		rec := postPreview(t, newPreviewRouter(h), `{"url":"https://notes.example/no-date"}`, "203.0.113.81:9")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"created_at":null`) {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		body := decodePreview(t, rec)
		article, _ := body["article"].(map[string]any)
		if body["channel"] != "blog" || body["created_at"] != nil || article["published_time"] != nil || article["site_name"] != "Notes" {
			t.Fatalf("undated blog = %#v", body)
		}
	})

	t.Run("metrics missing -> null", func(t *testing.T) {
		page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Host == "publish.twitter.com":
				http.Redirect(w, r, "https://publish.x.com/oembed?"+r.URL.RawQuery, http.StatusMovedPermanently)
			case r.Host == "publish.x.com":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(oembed)
			case r.Host == "cdn.syndication.twimg.com" && r.URL.Query().Get("id") == "20":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(missing)
			case r.Host == "cdn.syndication.twimg.com" && r.URL.Query().Get("id") == "22":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(zero)
			default:
				http.NotFound(w, r)
			}
		}))
		t.Cleanup(page.Close)
		h := &PreviewHandler{Limiter: NewIPRateLimiter(20, time.Minute), Fetch: pinnedPreviewFetcher(page, true)}
		router := newPreviewRouter(h)
		gone := decodePreview(t, postPreview(t, router, `{"url":"https://x.com/jack/status/20"}`, "203.0.113.81:7"))
		metrics, _ := gone["metrics"].(map[string]any)
		author, _ := gone["card_author"].(map[string]any)
		if gone["card_source"] != "syndication" || gone["created_at"] != nil || author["verified"] != nil || metrics["replies"] != nil || metrics["reposts"] != nil || metrics["likes"] != nil || metrics["views"] != nil {
			t.Fatalf("missing = %#v", gone)
		}
		kept := decodePreview(t, postPreview(t, router, `{"url":"https://x.com/ada/status/22"}`, "203.0.113.81:8"))
		keptMetrics, _ := kept["metrics"].(map[string]any)
		keptAuthor, _ := kept["card_author"].(map[string]any)
		if keptMetrics["likes"] != float64(0) || keptAuthor["verified"] != false || keptMetrics["reposts"] != nil {
			t.Fatalf("zero = %#v author %#v", keptMetrics, keptAuthor)
		}
	})
}

func TestPreviewImageProxyAllowsYouTubeAndSameHost(t *testing.T) {
	ginMode(t)
	page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "www.victormotricala.it" && r.URL.Path == "/off" {
			http.Redirect(w, r, "https://cdn.example/stolen.jpg", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("jpeg-" + r.Host))
	}))
	t.Cleanup(page.Close)
	fetch := preview.Fetcher{
		LookupIP: func(_ context.Context, host string) ([]net.IP, error) {
			switch host {
			case "i.ytimg.com", "www.victormotricala.it":
				return []net.IP{net.ParseIP("203.0.113.10")}, nil
			default:
				t.Fatalf("resolved %s", host)
				return nil, io.ErrUnexpectedEOF
			}
		},
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, page.Listener.Addr().String())
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	h := &PreviewHandler{Fetch: fetch}
	router := gin.New()
	router.GET("/api/preview/img", h.Image)

	yt := httptest.NewRequest(http.MethodGet, "/api/preview/img?u="+("https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault-d171.jpg"), nil)
	ytRec := httptest.NewRecorder()
	router.ServeHTTP(ytRec, yt)
	if ytRec.Code != http.StatusOK || ytRec.Body.String() != "jpeg-i.ytimg.com" {
		t.Fatalf("ytimg = %d %s", ytRec.Code, ytRec.Body.String())
	}

	blog := httptest.NewRequest(http.MethodGet, "/api/preview/img?u=https://www.victormotricala.it/pic-d171.webp&page=https://www.victormotricala.it/ai/mcp-server", nil)
	blogRec := httptest.NewRecorder()
	router.ServeHTTP(blogRec, blog)
	if blogRec.Code != http.StatusOK || blogRec.Body.String() != "jpeg-www.victormotricala.it" {
		t.Fatalf("blog = %d %s", blogRec.Code, blogRec.Body.String())
	}

	off := httptest.NewRequest(http.MethodGet, "/api/preview/img?u=https://www.victormotricala.it/off&page=https://www.victormotricala.it/ai/mcp-server", nil)
	offRec := httptest.NewRecorder()
	router.ServeHTTP(offRec, off)
	body := decodePreview(t, offRec)
	if offRec.Code != http.StatusBadRequest || body["code"] != "image_host" {
		t.Fatalf("redirect = %d %s", offRec.Code, offRec.Body.String())
	}
}
