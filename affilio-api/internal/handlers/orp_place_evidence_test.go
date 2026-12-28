package handlers

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"affilio-api/internal/config"
	"affilio-api/internal/database"
	"affilio-api/internal/orp"
)

func TestPlaceChecksAndRechecksThePublishedMention(t *testing.T) {
	const origin = "https://hub.example:8443"
	const post = "https://blog.example/article"
	const anchor = `<a href="https://hub.example:8443/go/tk_1">the app</a>`
	const label = "Paid mention"
	const direct = `<a rel="sponsored" href="https://app.example/">the app</a>`
	deal := database.ORPDeal{Tracking: json.RawMessage(`{"tracking":[{"obligation":"place","token":"tk_1","code":"SAVE20"}]}`)}
	copyTerms := map[string]any{"copy": `"It's the app" - try it.`, "must_include": []any{"early access", "this week"}}
	directTerms := map[string]any{"direct": true, "copy": "Try the app"}
	for _, tc := range []struct {
		name, page string
		content    map[string]any
		reason     string
	}{
		{"disclosure in comment", `<!--Paid mention-->` + anchor, nil, "disclosure_missing"},
		{"disclosure in script", `<script>Paid mention</script>` + anchor, nil, "disclosure_missing"},
		{"disclosure in style", `<style>Paid mention</style>` + anchor, nil, "disclosure_missing"},
		{"disclosure in template", `<template>Paid mention</template>` + anchor, nil, "disclosure_missing"},
		{"disclosure in noscript", `<noscript>Paid mention</noscript>` + anchor, nil, "disclosure_missing"},
		{"disclosure in head", `<head><title>Paid mention</title></head>` + anchor, nil, "disclosure_missing"},
		{"disclosure in image description", `<img alt="Paid mention">` + anchor, nil, "disclosure_missing"},
		{"hidden ancestor", `<div hidden><span>Paid mention</span></div>` + anchor, nil, "disclosure_missing"},
		{"hidden by display", `<p style="color:red; DISPLAY : None !important;">Paid mention</p>` + anchor, nil, "disclosure_missing"},
		{"visible to readers", `<p aria-hidden="true">Paid&nbsp;<b>MENTION</b></p>` + anchor, nil, ""},
		{"visible code", label + ` <span>SA<b>VE</b>20</span>`, nil, ""},
		{"hidden code", label + `<div style="visibility: hidden"><b>SAVE20</b></div>`, nil, "link_missing"},
		{"visible tracking link", label + anchor, nil, ""},
		{"link with inline style", label + `<a style="display:inline" aria-hidden="true" href="/go/tk_1">app</a>`, nil, ""},
		{"hidden anchor", label + `<a style="visibility:hidden" href="/go/tk_1">app</a>`, nil, "link_missing"},
		{"other base", `<base href="https://other.example/">` + label + `<a href="/go/tk_1">app</a>`, nil, "link_missing"},
		{"hidden tracking link", label + `<div hidden>` + anchor + `</div>`, nil, "link_missing"},
		{"text in paragraph", label + `<p>/go/tk_1</p>`, nil, "link_missing"},
		{"other host", label + `<a href="https://other.example/go/tk_1">app</a>`, nil, "link_missing"},
		{"other token", label + `<a href="/go/tk_12">app</a>`, nil, "link_missing"},
		{"other path", label + `<a href="https://hub.example:8443/news/go/tk_1">app</a>`, nil, "link_missing"},
		{"site in a folder", label + `<a href="/news/go/tk_1">app</a>`, nil, ""},
		{"site with www", label + `<a href="https://www.blog.example/go/tk_1">app</a>`, nil, ""},
		{"query only", label + `<a href="/news?path=/go/tk_1">app</a>`, nil, "link_missing"},
		{"escaped link", label + `<a href="//HUB.example:8443/go&#47;tk_1/?a=1&amp;b=2">app</a>`, nil, ""},
		{"local path", label + `<a href="/go/tk_1">app</a>`, nil, ""},
		{"publisher redirect", label + `<a href="https://blog.example/go/tk_1">app</a>`, nil, ""},
		{"default HTTPS port", label + `<a href="https://blog.example:443/go/tk_1">app</a>`, nil, ""},
		{"other port", label + `<a href="https://hub.example:8444/go/tk_1">app</a>`, nil, "link_missing"},
		{"original public base", label + `<a href="` + config.DefaultPublicBaseURL + `/go/tk_1">app</a>`, nil, ""},
		{"public site", label + `<a href="` + orp.PublicHost + `/go/tk_1">app</a>`, nil, ""},
		{"plain text", "Paid mention https://short.example/go/tk_1", nil, ""},
		{"copy across link", label + `<p>“IT’S&nbsp;` + anchor + `” — try it.</p>Early<br>access this week`, copyTerms, ""},
		{"copy across blocks", label + anchor + `<main>Try</main><aside>the app</aside>`, map[string]any{"copy": "Try the app"}, ""},
		{"copy missing", label + anchor + " early access this week", copyTerms, "content_mismatch"},
		{"one phrase missing", label + anchor + ` "It's the app" - try it. Early access <span hidden>this week</span>`, copyTerms, "content_mismatch"},
		{"phrases without copy", label + anchor, map[string]any{"must_include": []any{"the app", "this week"}}, "content_mismatch"},
		{"direct link and copy", label + " Try " + direct, directTerms, ""},
		{"direct link without copy", label + direct, directTerms, "content_mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obligation := map[string]any{"action": "place", "id": "place", "content": tc.content, "destination": "https://app.example/"}
			terms := map[string]any{"disclosure": map[string]any{"label": label}, "obligations": []any{obligation}}
			checkPlacePage(t, deal, terms, origin, "proof_url", post, tc.page, tc.reason)
		})
	}
}

func TestPlatformChecksAndRechecksReadThePostAndAllowRewrittenLinks(t *testing.T) {
	deal := database.ORPDeal{Parties: json.RawMessage(`{"tracking":[{"obligation":"place","token":"tk_1"}]}`)}
	obligation := map[string]any{"action": "place", "id": "place", "proof": []any{"platform_check"}, "content": map[string]any{"copy": "Try it"}}
	terms := map[string]any{"disclosure": map[string]any{"label": "Paid"}, "obligations": []any{obligation}}
	for _, tc := range []struct{ name, post, page, reason string }{
		{"X embed", "https://x.com/notes/status/123", `{"html":"<p>Paid Try it https://short.example/go/tk_1</p>"}`, ""},
		{"YouTube text", "https://youtu.be/abcd", `{"title":"Paid Try it /go/tk_1"}`, ""},
		{"missing copy", "https://x.com/notes/status/123", `{"html":"<p>Paid /go/tk_1</p>"}`, "content_mismatch"},
		{"missing disclosure", "https://x.com/notes/status/123", `{"html":"<p hidden>Paid</p>Try it /go/tk_1"}`, "disclosure_missing"},
		{"ordinary HTML", "https://x.com/notes/status/123", `<p>Paid Try it /go/tk_1</p>`, "link_missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkPlacePage(t, deal, terms, "https://hub.example", "platform_check", tc.post, tc.page, tc.reason)
		})
	}
}

func checkPlacePage(t *testing.T, deal database.ORPDeal, terms map[string]any, origin, method, post, page, reason string) {
	t.Helper()
	h := &ORPHost{Entry: &AgentEntry{BaseURL: origin}, FetchProof: staticFetch(page, 200, true)}
	obligation := orp.ObligationMap(terms, "place")
	ctx := context.Background()
	got, checked := h.checkProof(ctx, origin, deal, obligation, terms, method, post, post)
	if !checked || got.reason != reason || (got.result == "verified") != (reason == "") {
		t.Errorf("first check = %s %q, want reason %q", got.result, got.reason, reason)
	}
	content, _ := obligation["content"].(map[string]any)
	if reason == "" && content != nil && got.found["content"] != true {
		t.Errorf("missing content in %v", got.found)
	}
	_, dns := orp.Origin(origin, "", "")
	w := &disputeWork{deal: &deal, terms: terms, dns: dns, now: time.Now().UTC()}
	row := map[string]any{"id": "place", "state": "verified", "verified_at": w.stamp(), "method": method, "url": post}
	h.lookAt(ctx, w, row)
	if (row["gone_since"] != nil) != (reason != "") || (reason == "" && row["receipt"] == nil) {
		t.Errorf("recheck = %v, want reason %q", row, reason)
	}
}
