package a2ui

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func examples(t *testing.T) []Surface {
	t.Helper()
	a, err := (OwnerApproval{PlacementID: "p1", OfferTitle: "Inbox", MakerName: "Studio", PlacementCopy: "Try Inbox", MaxLiability: "Unbounded", OwnerApprovalURL: "https://allagio.dev/owner/placements/p1", TestMode: true}).Surface()
	if err != nil {
		t.Fatal(err)
	}
	p, err := (SponsoredPlacement{PlacementID: "p1", OfferID: "o1", Headline: "Inbox", Summary: "Try Inbox", TrackedURL: "/v1/go/p1", VerifiedPlacements90d: 2}).Surface()
	if err != nil {
		t.Fatal(err)
	}
	o, err := (OfferCard{OfferID: "o1", OfferTitle: "Inbox", Category: "Email", CommissionTerms: "20%", BudgetAudienceFit: "Free for teams"}).Surface()
	if err != nil {
		t.Fatal(err)
	}
	return []Surface{a, p, o}
}

func TestSurfaces(t *testing.T) {
	for i, s := range examples(t) {
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		var decoded Surface
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		if err := ValidateSurface(decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.Version != "1.0" || decoded.MimeType != "application/a2ui+json" || decoded.Root.Type != "Card" || decoded.Template != []string{TemplateOwnerApproval, TemplateSponsoredPlacement, TemplateOfferCard}[i] {
			t.Fatalf("wrong envelope: %s", raw)
		}
		for _, key := range []string{"owner_email", "site_id", "payment_method", "api_key", "access_token", "client_secret", "card_number"} {
			if strings.Contains(string(raw), key) {
				t.Fatalf("unexpected %s", key)
			}
			s.DataModel[key] = "private"
			if ValidateSurface(s) == nil {
				t.Fatalf("allowed %s", key)
			}
			delete(s.DataModel, key)
		}
	}
}

func TestRejectUnsafeComponentsAndData(t *testing.T) {
	for _, count := range []any{"3", -1, 1.5} {
		s := examples(t)[2]
		s.DataModel["verified_placements_90d"] = count
		if ValidateSurface(s) == nil {
			t.Errorf("accepted invalid count %#v", count)
		}
	}
	for _, kind := range []string{"Html", "Iframe", "Script", "Image", "WebView", "text"} {
		s := examples(t)[0]
		s.Root.Children[0].Children = append(s.Root.Children[0].Children, Component{Type: kind})
		if ValidateSurface(s) == nil {
			t.Errorf("accepted %s", kind)
		}
	}
	for _, s := range examples(t)[:2] {
		s.Root.Children[0].Children[0] = text("Sponsored")
		if ValidateSurface(s) == nil {
			t.Error("accepted missing badge")
		}
		s.Root.Children[0].Children[0] = badge("Sponsored")
		s.Root.Children[0].Children[0].Props["hidden"] = "true"
		if ValidateSurface(s) == nil {
			t.Error("accepted hidden badge")
		}
	}
	for _, value := range []string{"<script", "<Iframe>", "<svg", "<style", "<IMG", "<b>text</b>", "onerror=run", "onLoad = fn", "javascript:alert(1)", "alert(1)", "owner@example.org", "Bearer test", "sk_live_example", "4242 4242 4242 4242", "+1 202 555 0123"} {
		s := examples(t)[2]
		s.Root.Children[0].Children[0].Props["text"] = value
		if ValidateSurface(s) == nil {
			t.Errorf("accepted unsafe prop %q", value)
		}
		s = examples(t)[2]
		s.DataModel["offer_title"] = value
		if ValidateSurface(s) == nil {
			t.Errorf("accepted unsafe field %q", value)
		}
	}
}

func TestActionTargets(t *testing.T) {
	for _, target := range []string{"javascript:run()", "data:text/html,x", "vbscript:x", "//other.test", "/\\other.test", "https:evil", "https://user:pass@test", "/go?token=secret", "ftp://other.test"} {
		if _, err := (SponsoredPlacement{PlacementID: "p1", TrackedURL: target}).Surface(); err == nil {
			t.Errorf("accepted %q", target)
		}
	}
	for _, target := range []string{"https://allagio.dev/v1/go/p1", "http://localhost:8080/v1/go/p1", "/v1/go/p1"} {
		if _, err := (SponsoredPlacement{PlacementID: "p1", TrackedURL: target}).Surface(); err != nil {
			t.Error(err)
		}
	}
	s := examples(t)[0]
	nodes := s.Root.Children[0].Children
	buttons := nodes[len(nodes)-1].Children
	for i, label := range []string{"Approve", "Decline"} {
		if buttons[i].Props["label"] != label || buttons[i].Action.URL != s.DataModel["owner_approval_url"] {
			t.Fatal("missing review button")
		}
	}
	buttons[0].Action.URL = "https://other.test/owner/placements/p1"
	if ValidateSurface(s) == nil {
		t.Error("accepted a different action target")
	}
}

func TestWantsA2UI(t *testing.T) {
	for _, tc := range []struct {
		path, accept string
		want         bool
	}{
		{"/", "", false}, {"/?include_a2ui=false", "application/json", false}, {"/?include_a2ui=1", "", true}, {"/?include_a2ui=true", "", true},
		{"/", "application/json, application/a2ui+json; q=0.9", true}, {"/", "application/a2ui+json-invalid", false},
		{"/", "application/a2ui+json; q=0.000", false},
	} {
		req := httptest.NewRequest("GET", tc.path, nil)
		req.Header.Set("Accept", tc.accept)
		if WantsA2UI(req) != tc.want {
			t.Errorf("wrong opt-in: %+v", tc)
		}
	}
}
