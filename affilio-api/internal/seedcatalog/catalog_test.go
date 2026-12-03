package seedcatalog

import (
	"strings"
	"testing"
)

func TestQuotedCommissionNotInSource(t *testing.T) {
	p := Program{
		ID:          "bad-commission",
		Programma:   "Example tool",
		Status:      "verified",
		Payout:      "25%",
		Commission:  "a revenue share with no figure",
		Fonte:       "https://example.com/affiliates",
		ApplyURL:    "https://example.com/affiliates",
		LastChecked: "2026-10-01",
	}
	if ClaimsReason(p) != ReasonCommissionNotInSource {
		t.Fatalf("claims reason %q", ClaimsReason(p))
	}
	text, source, withheld := CommissionStored(p)
	if !withheld || text != "" || source != "https://example.com/affiliates" {
		t.Fatalf("stored text %q source %q withheld %v", text, source, withheld)
	}
	if _, _, blocked := blockReason(p); blocked {
		t.Fatal("a claims mismatch must be stored with the commission text withheld")
	}
	if ListingTrust(p) == TrustVerified {
		t.Fatal("file status verified must not become listing_trust verified")
	}
}

func TestCookieNumberNotInSource(t *testing.T) {
	days := 90
	p := Program{
		ID:         "pawns-affiliate",
		Status:     "verified_not_joined",
		Payout:     "up to 20% lifetime commission on referral payouts; also $3 invite bonus structure",
		CookieDays: &days,
		Fonte:      "https://pawns.app/partners/",
		ApplyURL:   "https://pawns.app/partners/",
	}
	if ClaimsReason(p) != ReasonCommissionNotInSource {
		t.Fatal("cookie 90 is not in the payout text")
	}
}

func TestQuoteThatContainsItsNumbersPasses(t *testing.T) {
	days := 14
	p := Program{
		ID:          "jasper-marketing-affiliate",
		Status:      "verified",
		Payout:      "25% of subscription price for first 12 months; 30% if 100 leads",
		PayoutQuote: "Commission means an amount equal to twenty-five percent (25%) of the subscription price. We will pay you Commission for each new Customer during the first twelve (12) months. fourteen (14) days.",
		CookieDays:  &days,
		Fonte:       "https://www.jasper.ai/legal/affiliates",
		ApplyURL:    "https://www.jasper.ai/legal/affiliates",
	}
	if ClaimsReason(p) != "" {
		t.Fatal(ClaimsReason(p))
	}
	if ListingTrust(p) != TrustUnverified {
		t.Fatalf("trust %s", ListingTrust(p))
	}
}

func TestJoinedFromAffiliateLinkOnFile(t *testing.T) {
	p := Program{ID: "elevenlabs-creator-affiliate", Status: "joined", Programma: "ElevenLabs Creator Affiliate Program", HasReferralLink: true}
	if ListingTrust(p) != TrustJoined {
		t.Fatal("joined with has_referral_link and no URL is joined")
	}
	p.HasReferralLink = false
	if ListingTrust(p) != TrustUnverified {
		t.Fatal("joined without a link on file stays unverified")
	}
	p.ReferralLink = "https://example.com/r/elevenlabs"
	if ListingTrust(p) != TrustJoined {
		t.Fatal("joined with a referral URL is joined")
	}
}

func TestSkipStatusesAndPartnerWord(t *testing.T) {
	for _, status := range []string{"program_inactive", "waitlist", "candidate"} {
		if !Skipped(status) {
			t.Fatal(status)
		}
	}
	if Skipped("verified") || Skipped("joined") || Skipped("verified_not_approved") {
		t.Fatal("importable status was skipped")
	}
	if PublicCopy("beehiiv Partner Program") != "beehiiv Program" {
		t.Fatalf("name %q", PublicCopy("beehiiv Partner Program"))
	}
	if got := PublicCopy("Fathom Analytics Partners Program"); got != "Fathom Analytics Program" || strings.Contains(strings.ToLower(got), "partner") {
		t.Fatalf("fathom %q", got)
	}
	for _, name := range []string{"Acme Partners", "Northwind Partners"} {
		got := PublicCopy(name)
		if got != strings.TrimSuffix(name, " Partners") || strings.Contains(strings.ToLower(got), "partner") {
			t.Fatalf("plural %q became %q", name, got)
		}
	}
	if PublicCopy("PartnerStack") != "PartnerStack" {
		t.Fatal("PartnerStack was stripped")
	}
}

func TestSharedPortalClaimKeepsOtherPrograms(t *testing.T) {
	acme := "https://market.partnerstack.com/page/acme"
	beta := "https://market.partnerstack.com/page/beta"
	if SameClaim("https://market.partnerstack.com", acme) || SameClaim("https://market.partnerstack.com", beta) {
		t.Fatal("portal host alone claims a program")
	}
	if !SameClaim(acme, acme) {
		t.Fatal("program A does not claim itself")
	}
	if SameClaim(acme, beta) {
		t.Fatal("program A claims program B on partnerstack")
	}
	if SameClaim("https://partners.dub.co/durable/apply", "https://partners.dub.co/other/apply") {
		t.Fatal("dub.co slug matched a different program")
	}
	if !SameClaim("https://partners.dub.sh/durable/apply", "https://partners.dub.sh/durable") {
		t.Fatal("dub.sh program slug did not match")
	}
	if !SameClaim("https://dash.partnerstack.com/application?company=acme", "https://dash.partnerstack.com/application?company=acme") {
		t.Fatal("company slug did not match")
	}
	if SameClaim("https://dash.partnerstack.com/application?company=acme", "https://dash.partnerstack.com/application?company=beta") {
		t.Fatal("company slug claimed a different program")
	}
	if !SameClaim("https://kit.example", "https://kit.example/affiliates") {
		t.Fatal("brand domain did not match its listing")
	}
	if SameClaim("https://kit.example", "https://other.example/affiliates") {
		t.Fatal("brand domain matched a different host")
	}
}

func TestMissingLastCheckedIsNotStored(t *testing.T) {
	p := Program{
		ID: "undated", Status: "verified", PayoutQuote: "Earn 10% of sales.",
		Fonte: "https://example.com/affiliates", ApplyURL: "https://example.com/affiliates",
	}
	kind, detail, blocked := blockReason(p)
	if !blocked || kind != "skip" || detail != "no_last_checked" {
		t.Fatalf("block %s %s %v", kind, detail, blocked)
	}
}

func TestPlacementIsVictorOnlyForJoined(t *testing.T) {
	t.Setenv("ALLAGIO_VICTOR_DOMAINS", "notes.example")
	if PlacementAllowed("victor", "other.example") {
		t.Fatal("joined listing placed off the publisher's properties")
	}
	if !PlacementAllowed("victor", "notes.example") {
		t.Fatal("publisher property refused")
	}
	if !PlacementAllowed("", "other.example") {
		t.Fatal("unverified listing is not limited to one publisher")
	}
}
