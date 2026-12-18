package preview

import (
	"os"
	"testing"
)

func TestSyndicationTokenMatchesEmbedWidget(t *testing.T) {
	// Vectors from Node's Number.prototype.toString(36), then zeros and dots removed.
	want := map[string]string{
		"20":                  "6dq1a2xwd93",
		"2120200364754432397": "55tfltnm",
		"2122427873642332320": "557sxqtk2zb",
		"1234567890123456789": "2zqic77uqyk",
		"1288158940940222464": "34evcdrq711",
		"1668680561921038336": "41mbbppzkg",
	}
	for id, token := range want {
		if got := syndicationToken(id); got != token {
			t.Fatalf("%s token = %s, want %s", id, got, token)
		}
	}
	if syndicationURL("2120200364754432397") != "https://cdn.syndication.twimg.com/tweet-result?id=2120200364754432397&token=55tfltnm" {
		t.Fatalf("syndication url = %s", syndicationURL("2120200364754432397"))
	}
}

func TestParseSyndicationImageAndText(t *testing.T) {
	image, err := os.ReadFile("testdata/x_card_image.json")
	if err != nil {
		t.Fatal(err)
	}
	card, ok := parseSyndication("2120200364754432397", image)
	if !ok || card.Source != cardSourceSyndication || card.Author == nil || card.Author.Handle != "VictorMotricala" || card.Author.Name != "Victor Motricala" {
		t.Fatalf("image card = %#v ok=%v", card, ok)
	}
	if card.Author.AvatarURL == "" || card.PostURL != "https://x.com/VictorMotricala/status/2120200364754432397" || len(card.Images) != 1 {
		t.Fatalf("image fields = %#v", card)
	}
	if card.Images[0].Width != 1080 || card.Images[0].Height != 1920 || !allowlistedImageURL(card.Images[0].URL) {
		t.Fatalf("image media = %#v", card.Images[0])
	}

	text, err := os.ReadFile("testdata/x_card_text.json")
	if err != nil {
		t.Fatal(err)
	}
	plain, ok := parseSyndication("20", text)
	if !ok || plain.Author == nil || plain.Author.Handle != "jack" || len(plain.Images) != 0 || plain.PostURL != "https://x.com/jack/status/20" {
		t.Fatalf("text card = %#v ok=%v", plain, ok)
	}
}

func TestParseSyndicationDropsForeignImageHost(t *testing.T) {
	body := []byte(`{"__typename":"Tweet","user":{"name":"Ada","screen_name":"ada","profile_image_url_https":"https://evil.example/a.jpg"},"photos":[{"url":"https://images.example/pic.jpg","width":10,"height":12}]}`)
	card, ok := parseSyndication("20", body)
	if !ok || card.Author == nil || card.Author.AvatarURL != "" || len(card.Images) != 0 {
		t.Fatalf("foreign images leaked: %#v", card)
	}
}

func TestAllowlistedImageHostIsExact(t *testing.T) {
	for _, raw := range []string{
		"http://pbs.twimg.com/a.jpg",
		"https://pbs.twimg.com.evil.com/a.jpg",
		"https://evil.pbs.twimg.com/a.jpg",
		"https://user:pass@pbs.twimg.com/a.jpg",
		"https://abs.twimg.com:444/a.jpg",
		"https://127.0.0.1/a.jpg",
	} {
		if allowlistedImageURL(raw) {
			t.Fatalf("allowed %s", raw)
		}
	}
	for _, raw := range []string{
		"https://pbs.twimg.com/media/a.jpg",
		"https://PBS.TWIMG.COM/media/a.jpg",
		"https://abs.twimg.com/emoji/a.png",
		"https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg",
	} {
		if !allowlistedImageURL(raw) {
			t.Fatalf("refused %s", raw)
		}
	}
}
