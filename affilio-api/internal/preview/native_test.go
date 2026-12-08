package preview

import "testing"

func TestNativeCountsStayNullWhenMissing(t *testing.T) {
	if got := intFromRaw(nil); got != nil {
		t.Fatalf("missing = %v", *got)
	}
	if got := intFromRaw([]byte("null")); got != nil {
		t.Fatalf("null = %v", *got)
	}
	if got := intFromRaw([]byte("0")); got == nil || *got != 0 {
		t.Fatalf("zero = %v", got)
	}
	if got := intFromRaw([]byte("-1")); got != nil {
		t.Fatalf("negative = %v", *got)
	}
	if got := intFromRaw([]byte("1.5")); got != nil {
		t.Fatalf("float = %v", *got)
	}
	if got := viewsCount([]byte(`{"count":"12"}`)); got == nil || *got != 12 {
		t.Fatalf("views string = %v", got)
	}
	if got := viewsCount(nil); got != nil {
		t.Fatalf("views missing = %v", *got)
	}
	body := []byte(`{"__typename":"Tweet","created_at":"2026-11-10T17:02:13.000Z","favorite_count":1,"conversation_count":1,"video":{"viewCount":0,"poster":"https://pbs.twimg.com/ext_tw_video_thumb/fable.jpg","durationMs":55509},"user":{"name":"Victor","screen_name":"VictorMotricala","verified":false,"is_blue_verified":true},"mediaDetails":[{"type":"video","media_url_https":"https://pbs.twimg.com/ext_tw_video_thumb/fable.jpg","original_info":{"width":1080,"height":1920},"video_info":{"duration_millis":55509}}]}`)
	card, ok := parseSyndication("2120200364754432397", body)
	if !ok || card.CreatedAt != "2026-11-10T17:02:13Z" || card.Author == nil || card.Author.Verified == nil || !*card.Author.Verified {
		t.Fatalf("card = %#v", card)
	}
	if card.Metrics.Likes == nil || *card.Metrics.Likes != 1 || card.Metrics.Replies == nil || *card.Metrics.Replies != 1 || card.Metrics.Reposts != nil || card.Metrics.Views != nil {
		t.Fatalf("metrics = %#v", card.Metrics)
	}
	if len(card.Images) != 1 || card.Images[0].Kind != "video" || card.Images[0].DurationS == nil || *card.Images[0].DurationS != 55 {
		t.Fatalf("media = %#v", card.Images)
	}
	zero := []byte(`{"__typename":"Tweet","favorite_count":0,"user":{"screen_name":"ada"}}`)
	zeroCard, ok := parseSyndication("20", zero)
	if !ok || zeroCard.Metrics.Likes == nil || *zeroCard.Metrics.Likes != 0 || zeroCard.Author.Verified != nil || zeroCard.CreatedAt != "" {
		t.Fatalf("zero card = %#v", zeroCard)
	}
	classic, ok := isoTimestamp("Tue Nov 10 17:02:13 +0000 2026")
	if !ok || classic != "2026-11-10T17:02:13Z" {
		t.Fatalf("classic = %q", classic)
	}
	rome, ok := isoTimestamp("2026-11-10T12:11:03+01:00")
	if !ok || rome != "2026-11-10T11:11:03Z" {
		t.Fatalf("rome = %q", rome)
	}
	if sameHostImageURL("https://cdn.example/a.jpg", "https://www.victormotricala.it/ai/post") {
		t.Fatal("foreign host was allowed")
	}
	if !sameHostImageURL("https://www.victormotricala.it/pic.webp", "https://www.victormotricala.it/ai/post") {
		t.Fatal("same host was refused")
	}
	if sameHostImageURL("https://www.victormotricala.it/pic.webp", "https://victormotricala.it/ai/post") {
		t.Fatal("www was treated as the same host")
	}
}
