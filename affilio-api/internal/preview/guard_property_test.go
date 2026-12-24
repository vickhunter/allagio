package preview

import (
	"math/rand"
	"net"
	"testing"
)

func TestUnsupportedHostProperty(t *testing.T) {
	rng := rand.New(rand.NewSource(159))
	hosts := []struct{ suffix, channel string }{
		{"instagram.com", "instagram"},
		{"linkedin.com", "linkedin"},
		{"lnkd.in", "linkedin"},
		{"tiktok.com", "tiktok"},
		{"pinterest.com", "pinterest"},
		{"pin.it", "pinterest"},
	}
	labels := []string{"www", "m", "vm", "mobile", "abc"}
	for i := 0; i < 40; i++ {
		item := hosts[rng.Intn(len(hosts))]
		host := item.suffix
		if rng.Intn(2) == 0 {
			host = labels[rng.Intn(len(labels))] + "." + host
		}
		channel, ok := unsupportedChannel(host)
		if !ok || channel != item.channel {
			t.Fatalf("%s -> %s %v", host, channel, ok)
		}
		cc := "pinterest." + string(rune('a'+rng.Intn(26))) + string(rune('a'+rng.Intn(26)))
		channel, ok = unsupportedChannel("www." + cc)
		if !ok || channel != "pinterest" {
			t.Fatalf("%s -> %s %v", cc, channel, ok)
		}
	}
	for _, host := range []string{"notinstagram.com", "instagram.com.evil.com", "pinterest.com.evil.com", "example.com", "pin.example"} {
		if _, ok := unsupportedChannel(host); ok {
			t.Fatalf("lookalike %s was unsupported", host)
		}
	}
}

func TestBlockedIPProperty(t *testing.T) {
	rng := rand.New(rand.NewSource(1591))
	for i := 0; i < 30; i++ {
		samples := []net.IP{
			net.IPv4(10, byte(rng.Intn(256)), byte(rng.Intn(256)), byte(rng.Intn(256))),
			net.IPv4(127, byte(rng.Intn(256)), byte(rng.Intn(256)), byte(rng.Intn(256))),
			net.IPv4(192, 168, byte(rng.Intn(256)), byte(rng.Intn(256))),
			net.IPv4(169, 254, byte(rng.Intn(256)), byte(rng.Intn(256))),
			net.IPv4(100, byte(64+rng.Intn(64)), byte(rng.Intn(256)), byte(rng.Intn(256))),
			net.IPv4(240+byte(rng.Intn(16)), byte(rng.Intn(256)), byte(rng.Intn(256)), byte(rng.Intn(256))),
			net.ParseIP("::1"),
		}
		for _, ip := range samples {
			if !blockedIP(ip) {
				t.Fatalf("%s was public", ip)
			}
		}
		publicIP := net.IPv4(8, 8, byte(rng.Intn(256)), byte(1+rng.Intn(254)))
		if blockedIP(publicIP) {
			t.Fatalf("%s was blocked", publicIP)
		}
	}
}

func TestPublicImageURLProperty(t *testing.T) {
	rng := rand.New(rand.NewSource(1592))
	for i := 0; i < 20; i++ {
		name := randImageName(rng)
		raw := "https://cdn.example/" + name + ".jpg"
		if got := publicImageURL(raw); got != raw {
			t.Fatalf("%s -> %s", raw, got)
		}
		for _, bad := range []string{
			"data:image/gif;base64,aaaa",
			"file:///tmp/" + name,
			"javascript:alert(1)",
			"http://127.0.0.1/" + name + ".png",
			"http://169.254.169.254/" + name,
			"/" + name + ".jpg",
		} {
			if got := publicImageURL(bad); got != "" {
				t.Fatalf("%s kept as %s", bad, got)
			}
		}
	}
}

func randImageName(rng *rand.Rand) string {
	const alphabet = "abcdefghijklmnopqstuvwxyz"
	b := make([]byte, 6)
	for i := range b {
		b[i] = alphabet[rng.Intn(len(alphabet))]
	}
	return string(b)
}
