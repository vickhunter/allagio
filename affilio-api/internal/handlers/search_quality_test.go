package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"affilio-api/internal/seedcatalog"
)

// Each request says, in plain words, what one side of a deal looks for. want
// lists listing ids, catalog:<category> for any program of that category, or the
// name of a curated program.
// An empty want means that nothing listed fits.
var searchRequests = []struct {
	side, text string
	filter     map[string]any
	want       []string
}{
	{"customers", "I built an AI coding agent and need customers. Find blogs about AI", nil, []string{"sp_ai_blog"}},
	{"customers", "newsletter for indie hackers to sponsor my SaaS", nil, []string{"sp_indie_news"}},
	{"customers", "Instagram creators who post about travel", nil, []string{"sp_travel_ig"}},
	{"customers", "podcast ads for founders", nil, []string{"sp_podcast"}},
	{"customers", "swap a mention with another app", nil, []string{"of_habit"}},
	{"customers", "I vibe coded a recipe app, where can I promote it?", nil, []string{"sp_recipes"}},
	{"customers", "YouTube channel about fitness to promote my workout tracker", nil, []string{"sp_fitness_yt"}},
	{"customers", "developer blog read by Go programmers", nil, []string{"sp_dev_blog"}},
	{"customers", "put an ad in a finance app", nil, []string{"sp_budget_app"}},
	{"customers", "cerco un blog di viaggi per la mia app", nil, []string{"sp_it_blog"}},
	{"customers", "Discord community for SaaS", nil, []string{"sp_discord"}},
	{"customers", "UI design newsletter", nil, []string{"sp_design_news"}},
	{"customers", "places to get more readers for my AI product", map[string]any{"want": []any{"grow"}}, []string{"sp_ai_blog"}},
	{"earn", "I write a newsletter for freelancers, who wants to sponsor it?", nil, []string{"of_invoice"}},
	{"earn", "I have a blog about AI tools and want to earn from it", map[string]any{"want": []any{"earn"}}, []string{"of_ai_review", "catalog:ai-image", "catalog:ai-writing"}},
	{"earn", "My Instagram is about cooking, any paid posts?", map[string]any{"want": []any{"earn"}}, []string{"of_cook"}},
	{"earn", "Freelancing taught me that getting paid is half the work. In this post I share how I send every client a clear invoice on the day the project ends, how I follow up when the payment is late, and which habits keep my accounts in order without spending the weekend on them.", map[string]any{"want": []any{"earn"}}, []string{"of_invoice", "catalog:finance-invoicing"}},
	{"earn", "affiliate programs for VPN", nil, []string{"catalog:vpn-security", "Surfshark Affiliate Program"}},
	{"earn", "I review SEO tools on my blog", map[string]any{"want": []any{"earn"}}, []string{"of_seo"}},
	{"earn", "monetize my design tutorials with affiliate links", nil, []string{"catalog:design", "Adobe Affiliate Program"}},
	{"earn", "CRM affiliate program", nil, []string{"catalog:crm-sales", "HubSpot Affiliate Program", "Pipedrive Affiliate Program"}},
	{"earn", "my next article compares analytics tools for small shops", map[string]any{"want": []any{"earn"}}, []string{"catalog:analytics"}},
	{"earn", "pay me to repost on X, I have 5k followers", nil, []string{"of_repost"}},
	{"earn", "online courses affiliate for my study tips blog", map[string]any{"want": []any{"earn"}}, []string{"catalog:education-courses", "Teachable Affiliate Program", "Thinkific Affiliate Program", "Udemy Affiliate Program"}},
	{"earn", "email marketing software for bloggers", nil, emailPrograms},
	{"earn", "project management tool for freelancers", nil, projectPrograms},
	{"customers", "a newsletter about indie software", nil, []string{"sp_indie_news"}},
	{"earn", "an app to edit videos", nil, []string{"CapCut Affiliate Program", "InVideo Affiliate Program", "Descript Affiliate Program"}},
	{"earn", "software for accounting", nil, []string{"FreshBooks Affiliate Program", "catalog:finance-invoicing"}},
	{"earn", "a tool to schedule social media posts", nil, []string{"Buffer Affiliate Program", "Later Affiliate Program", "Hootsuite Affiliate Program", "Sprout Social Affiliate Program", "catalog:social-media"}},
	{"earn", "web hosting platform for WordPress", nil, []string{"Kinsta Affiliate Program", "Bluehost Affiliate Program", "SiteGround Affiliate Program"}},
	{"earn", "password manager app", nil, []string{"1Password Affiliate Program", "catalog:vpn-security"}},
	{"earn", "online store software", nil, []string{"Shopify Affiliate Program", "WooCommerce Affiliate Program", "catalog:ecommerce"}},
	{"nothing", "industrial steel bearings supplier", nil, nil},
	{"nothing", "tax lawyer in Boston with availability this week", nil, nil},
}

var emailPrograms = []string{
	"ConvertKit Affiliate Program", "ConvertKit Creator Pro", "Mailchimp Affiliate Program", "Brevo Affiliate Program",
}

var projectPrograms = []string{
	"ClickUp Affiliate Program", "Monday.com Affiliate Program", "Todoist Affiliate Program", "catalog:productivity-notes",
}

var searchSpaces = map[string]string{
	"sp_ai_blog":     `{"kind":"web.article","platform":"web","title":"Field notes on AI agents","topics":["software.ai"]}`,
	"sp_indie_news":  `{"kind":"newsletter.issue","platform":"newsletter","title":"Indie makers weekly","topics":["software.saas","business.startups"]}`,
	"sp_dev_blog":    `{"kind":"web.article","platform":"web","title":"Backend notes: Go and Postgres","topics":["software.devtools"]}`,
	"sp_travel_ig":   `{"kind":"social.post","platform":"instagram","title":"Slow travel in Italy","topics":["travel"]}`,
	"sp_recipes":     `{"kind":"web.article","platform":"web","title":"Weeknight pasta recipes","topics":["food.recipes"]}`,
	"sp_fitness_yt":  `{"kind":"video.segment","platform":"youtube","title":"Home workouts","topics":["health.fitness"]}`,
	"sp_podcast":     `{"kind":"audio.segment","platform":"podcast","title":"Founders talk marketing","topics":["business.marketing"]}`,
	"sp_budget_app":  `{"kind":"app.slot","platform":"app","title":"Budget planner home screen","topics":["finance.personal"]}`,
	"sp_habit_app":   `{"kind":"app.slot","platform":"app","title":"Habit tracker done screen","topics":["health.habits"]}`,
	"sp_design_news": `{"kind":"newsletter.dedicated","platform":"newsletter","title":"Design systems digest","topics":["design.ui"]}`,
	"sp_it_blog":     `{"kind":"web.article","platform":"web","title":"Appunti di viaggio e fotografia","topics":["travel.photography"],"languages":["it"]}`,
	"sp_discord":     `{"kind":"community.message","platform":"discord","title":"SaaS builders","topics":["software.saas"]}`,
}

var searchOffers = map[string]string{
	"of_invoice":   searchTerms("sponsored", "Newsletter mention for an invoicing app", "newsletter.issue", "Tell freelancers how they can send an invoice in a minute."),
	"of_habit":     searchTerms("swap", "Swap a slot in our habit tracker for an article mention", "web.article", "Mention the habit tracker app."),
	"of_ai_review": searchTerms("affiliate", "Commission for an AI code review tool", "web.article", "Show how you review a pull request with AI."),
	"of_cook":      searchTerms("sponsored", "Paid post for a meal planning app", "social.post", "Cook one of our recipes on Instagram."),
	"of_seo":       searchTerms("sponsored", "Review of an SEO audit tool", "web.article", "An honest review with your own results."),
	"of_repost":    searchTerms("repost", "Repost our launch thread", "social.repost", "Repost the thread on X."),
}

func searchTerms(kind, title, spaceKind, brief string) string {
	raw, err := json.Marshal(map[string]any{
		"title": title, "kind": kind, "disclosure": map[string]any{"label": "Sponsored", "lang": "en"},
		"obligations": []any{map[string]any{
			"id": "place", "by": "acceptor", "action": "place", "destination": "https://product.example/start",
			"space": map[string]any{"kinds": []any{spaceKind}}, "content": map[string]any{"link": true, "brief": brief}, "proof": []any{"link"},
		}},
	})
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func TestSearchFindsAGoodPartner(t *testing.T) {
	db, _, r, cleanup := newORP04(t)
	defer cleanup()
	_, party := joinParty(t, r)
	owner := ownerOfParty(party)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(context.Background(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	for id, space := range searchSpaces {
		exec(`INSERT INTO orp_spaces(id, owner_id, party, space, listed) VALUES($1, $2, $3, $4::jsonb || jsonb_build_object('id', $1::text), true)`, id, owner, party, space)
	}
	for id, terms := range searchOffers {
		exec(`INSERT INTO orp_offers(id, owner_id, party, terms, terms_hash, created_at, listed) VALUES($1, $2, $3, $4, 'sha256-' || $1, NOW(), true)`, id, owner, party, terms)
	}
	programs, rejected, err := seedcatalog.ParseExpansionFile(filepath.Join(repoRoot(t), "catalog", "expansion.jsonl"))
	if err != nil || len(programs) == 0 {
		t.Fatalf("catalog has %d programs, %d rejected: %v", len(programs), len(rejected), err)
	}
	if _, err := seedcatalog.Apply(context.Background(), db, programs, true); err != nil {
		t.Fatal(err)
	}
	category := map[string]string{}
	for _, program := range programs {
		category[seedcatalog.DisplayName(program)] = "catalog:" + program.Taxonomy
	}

	found, first := 0, 0
	for _, request := range searchRequests {
		body := map[string]any{"text": request.text}
		for key, value := range request.filter {
			body[key] = value
		}
		rec, doc := postJSON(t, r, http.MethodPost, "/orp/suggest", body, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("suggest %d %s", rec.Code, rec.Body.String())
		}
		items, _ := doc["items"].([]any)
		var got, shown []string
		for _, item := range items {
			id, name, score := searchCard(item)
			if known := category[name]; known != "" {
				id = known
			} else if name != "" && !strings.HasPrefix(id, "of_") {
				id = name
			}
			got = append(got, id)
			shown = append(shown, fmt.Sprintf("%s(%v)", id, score))
		}
		wanted := func(id string) bool { return slices.Contains(request.want, id) }
		hit := slices.ContainsFunc(got, wanted)
		best := len(got) > 0 && wanted(got[0])
		if len(request.want) == 0 {
			hit = len(got) == 0
			best = hit
		}
		if hit {
			found++
		}
		if best {
			first++
		}
		t.Logf("hit=%-5v first=%-5v %-9s %.50q -> %s", hit, best, request.side, request.text, strings.Join(shown, " "))
	}
	t.Logf("in the first three: %d of %d, first: %d", found, len(searchRequests), first)
	if found < 33 || first < 30 {
		t.Errorf("search got worse: %d requests found a good partner in the first three and %d first, want at least 33 and 30", found, first)
	}
}

// Without spaces that use the same words, broad words such as software are rare
// in the catalog. They must not decide the order.
func TestCatalogSearchRanksByTopic(t *testing.T) {
	db, _, r, cleanup := newORP04(t)
	defer cleanup()
	programs, _, err := seedcatalog.ParseExpansionFile(filepath.Join(repoRoot(t), "catalog", "expansion.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seedcatalog.Apply(context.Background(), db, programs, true); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string][]string{
		"email marketing software for bloggers":   {"ConvertKit Affiliate Program", "Mailchimp Affiliate Program", "ConvertKit Creator Pro"},
		"project management tool for freelancers": {"ClickUp Affiliate Program", "Monday.com Affiliate Program"},
		"a newsletter about indie software":       nil,
	} {
		items, _ := suggestFor(t, r, map[string]any{"text": text})["items"].([]any)
		var names []string
		for _, item := range items {
			_, name, _ := searchCard(item)
			names = append(names, name)
		}
		if len(names) < len(want) || !slices.Equal(names[:len(want)], want) || (want == nil && len(names) > 0) {
			t.Errorf("%q found %v, want %v first", text, names, want)
		}
	}
}

func searchCard(item any) (id, name string, score any) {
	card, _ := item.(map[string]any)
	fit, _ := card["fit"].(map[string]any)
	for _, kind := range []string{"space", "product", "offer"} {
		body, ok := card[kind].(map[string]any)
		if !ok {
			continue
		}
		id, _ = body["id"].(string)
		name, _ = body["name"].(string)
		if terms, ok := body["terms"].(map[string]any); ok {
			name, _ = terms["title"].(string)
		}
	}
	return id, name, fit["score"]
}
