package seedcatalog

import (
	"math/rand"
	"strings"
	"testing"
)

func TestPublicCopyProperty(t *testing.T) {
	rng := rand.New(rand.NewSource(156))
	keep := []string{"Acme", "Notes", "Daily", "Program", "PartnerStack", "partnership", "blue"}
	drop := []string{"partner", "partners", "Partner", "Partners"}
	for i := 0; i < 60; i++ {
		var words []string
		for j := 0; j < 2+rng.Intn(5); j++ {
			if rng.Intn(3) == 0 {
				words = append(words, drop[rng.Intn(len(drop))])
				continue
			}
			words = append(words, keep[rng.Intn(len(keep))])
		}
		input := strings.Join(words, " ")
		got := PublicCopy(input)
		if partnerWord.MatchString(got) {
			t.Fatalf("%q became %q", input, got)
		}
		var want []string
		for _, word := range words {
			if partnerWord.MatchString(word) {
				continue
			}
			want = append(want, word)
		}
		if got != strings.Join(want, " ") {
			t.Fatalf("%q became %q, want %q", input, got, strings.Join(want, " "))
		}
	}
}

func TestSameClaimProperty(t *testing.T) {
	rng := rand.New(rand.NewSource(1561))
	portals := []string{"partnerstack.com", "dub.co", "dub.sh", "impact.com", "awin.com"}
	for i := 0; i < 40; i++ {
		portal := portals[rng.Intn(len(portals))]
		slugA := "acme" + randSlug(rng)
		slugB := "beta" + randSlug(rng)
		host := "market." + portal
		root := "https://" + host + "/"
		a := "https://" + host + "/page/" + slugA
		b := "https://" + host + "/page/" + slugB
		same := "https://" + host + "/" + slugA + "/apply"
		if SameClaim(root, a) || SameClaim(a, root) || SameClaim(root, root) {
			t.Fatalf("empty slug matched %s", portal)
		}
		if SameClaim(a, b) {
			t.Fatalf("%s claimed %s", a, b)
		}
		if !SameClaim(a, same) || !SameClaim(same, a) {
			t.Fatalf("same slug did not match %s and %s", a, same)
		}
		brand := "https://kit" + randSlug(rng) + ".example/affiliates"
		other := "https://other" + randSlug(rng) + ".example/affiliates"
		if !SameClaim(brand, brand+"/join") || SameClaim(brand, other) {
			t.Fatalf("brand %s vs %s", brand, other)
		}
		withWWW := "https://www." + strings.TrimPrefix(strings.TrimPrefix(brand, "https://"), "http://")
		if SameClaim(brand, withWWW) {
			t.Fatalf("www was stripped: %s vs %s", brand, withWWW)
		}
	}
}

func TestListingTrustProperty(t *testing.T) {
	statuses := []string{"joined", "JOINED", " verified ", "unverified", "candidate", ""}
	links := []string{"", "  ", "https://example.com/r/acme"}
	for _, status := range statuses {
		for _, flag := range []bool{false, true} {
			for _, link := range links {
				got := ListingTrust(Program{Status: status, HasReferralLink: flag, ReferralLink: link})
				if got == TrustVerified {
					t.Fatalf("status %q returned verified", status)
				}
				wantJoined := strings.EqualFold(strings.TrimSpace(status), "joined") && (flag || strings.TrimSpace(link) != "")
				if wantJoined && got != TrustJoined {
					t.Fatalf("%q flag %v link %q -> %s", status, flag, link, got)
				}
				if !wantJoined && got != TrustUnverified {
					t.Fatalf("%q flag %v link %q -> %s", status, flag, link, got)
				}
			}
		}
	}
}

func randSlug(rng *rand.Rand) string {
	const alphabet = "abcdefghijklmnopqstuvwxyz0123456789"
	b := make([]byte, 3)
	for i := range b {
		b[i] = alphabet[rng.Intn(len(alphabet))]
	}
	return string(b)
}
