package handlers

import (
	"encoding/json"
	"fmt"
	"html"
	"strconv"
	"strings"

	"affilio-api/internal/database"
)

func humanDealMissing() string {
	return dealDocument("This deal is not on your account.", `<section class="card" data-deal-card data-state="missing">
<p class="eyebrow">Deal</p>
<h1>This deal is not on your account.</h1>
<p>Open your deals, or connect an agent if you are just getting started.</p>
<div class="actions"><a class="button" data-primary-action href="/owner/deals">Back to your deals</a><a class="button secondary" href="/owner/settings">Setup &amp; agents</a></div>
</section>`)
}

func humanDealPage(view ownerDeal, obligations json.RawMessage, conversions int64, totals []database.ORPOutcomeTotals) string {
	title := view.Title
	if title == "" {
		title = "Your deal"
	}
	var body strings.Builder
	body.WriteString(`<section class="card" data-deal-card data-state="`)
	body.WriteString(html.EscapeString(view.State))
	body.WriteString(`">`)
	eyebrow := kindWords(view.Kind)
	if eyebrow == "" {
		eyebrow = "Deal"
	}
	fmt.Fprintf(&body, `<p class="eyebrow">%s</p><h1>%s</h1>`, html.EscapeString(eyebrow), html.EscapeString(title))
	if view.Payout.Mode == "test" {
		body.WriteString(`<p class="mode"><span class="pill">Test mode</span></p>`)
	}
	body.WriteString(`<h2>Who</h2>`)
	body.WriteString(partyBlock(view))
	body.WriteString(`<h2>State</h2><p data-deal-state>`)
	body.WriteString(html.EscapeString(stateWords(view.State)))
	body.WriteString(`</p>`)
	for _, line := range workLines(obligations) {
		fmt.Fprintf(&body, `<p>%s</p>`, html.EscapeString(line))
	}
	body.WriteString(`<h2>Terms</h2>`)
	body.WriteString(termsBlock(view.Terms))
	body.WriteString(`<h2>Tracked link</h2>`)
	body.WriteString(trackBlock(view.Tracking))
	body.WriteString(`<h2>Receipt</h2>`)
	body.WriteString(receiptBlock(view.Tracking))
	body.WriteString(`<h2>Payout</h2>`)
	body.WriteString(payoutBlock(view, conversions, totals))
	if view.ID != "" {
		fmt.Fprintf(&body, `<p class="id-line"><code>%s</code><button type="button" class="copy-id" data-copy="%s">Copy</button></p>`, html.EscapeString(view.ID), html.EscapeString(view.ID))
	}
	body.WriteString(`<div class="actions"><a class="button secondary" href="/owner/deals">Back to your deals</a></div>`)
	body.WriteString(`</section>`)
	return dealDocument(title, body.String())
}

func dealDocument(title, main string) string {
	return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>` + html.EscapeString(title) + ` · Allagio</title>
<link rel="stylesheet" href="/assets/workspace.css">
<style>
  [data-deal]{overflow-wrap:anywhere}
  [data-deal] .card{max-width:560px;margin-left:auto;margin-right:auto}
  [data-deal] h1{font-size:22px;font-weight:650;letter-spacing:-.3px;line-height:1.3;margin:8px 0 0}
  [data-deal] h2{font-size:13px;font-weight:600;letter-spacing:.04em;text-transform:uppercase;color:var(--muted);margin:22px 0 8px}
  [data-deal] .mode{margin-top:12px}
  [data-deal] .button,[data-deal] button{min-height:44px;min-width:44px}
  [data-deal] .pill{text-transform:none;letter-spacing:0;font-family:var(--font-sans);font-size:12px;color:var(--muted);background:var(--tint);border-color:var(--line)}
  [data-deal] .parties{display:grid;gap:8px;margin:0}
  [data-deal] .parties div{padding:8px 0;border-bottom:1px solid var(--line)}
  [data-deal] .parties dt{font-weight:600;color:var(--ink);font-size:var(--text-ui)}
  [data-deal] .id-line,[data-deal] .link-line{display:flex;align-items:center;gap:8px;margin-top:6px}
  [data-deal] .id-line code,[data-deal] .link-line code{font-size:12px;color:var(--muted);background:transparent;overflow-wrap:anywhere}
  [data-deal] .copy-id,[data-deal] .button,[data-deal] button{min-height:44px}
  [data-deal] .copy-id{padding:8px 12px;background:transparent;color:var(--muted);border-color:var(--line);font-size:12px;font-weight:500}
  [data-deal] .actions{margin-top:22px}
  @media (max-width:700px){
    [data-deal] h1{font-size:20px}
    [data-deal] .actions{flex-direction:column;gap:8px}
    [data-deal] .actions>*{width:100%}
    [data-deal] .link-line{flex-direction:column;align-items:stretch}
  }
</style>
</head>
<body class="workspace">
<a class="skip" href="#main">Skip to content</a>
<div class="work-area" style="margin-left:0">
<header class="topbar"><a class="brand" href="/owner">Allagio<span class="brand-dot">↗</span></a><a href="/owner/deals">Deals</a></header>
<main id="main" data-deal>` + main + `</main>
</div>
<script>
document.querySelectorAll('[data-copy]').forEach(function (button) {
  button.addEventListener('click', function () {
    var value = button.getAttribute('data-copy') || '';
    var done = function () { button.textContent = 'Copied'; };
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(value).then(done);
  });
});
</script>
</body>
</html>`
}

func partyBlock(view ownerDeal) string {
	if len(view.Parties) == 0 {
		return `<p>The parties are not named on this deal.</p>`
	}
	var b strings.Builder
	b.WriteString(`<dl class="parties">`)
	for _, party := range view.Parties {
		fmt.Fprintf(&b, `<div><dt>%s</dt></div>`, html.EscapeString(partyLine(party)))
	}
	b.WriteString(`</dl>`)
	return b.String()
}

func partyLine(party ownerDealParty) string {
	role := roleWord(party.Role)
	who := party.Name
	if who == "" {
		if party.You {
			who = "You"
		} else {
			who = "The " + role
		}
	} else if party.You {
		who = party.Name + " (you)"
	} else {
		who = party.Name + " (" + role + ")"
	}
	if party.Terms != nil {
		if percent, ok := wholePercent(party.Terms["percent"]); ok {
			verb := "gets"
			if party.Role == "offerer" {
				verb = "keeps"
			}
			return who + " " + verb + " " + percent + "%"
		}
	}
	if party.You && party.Name == "" {
		return "You are the " + role
	}
	return who + " is the " + role
}

func roleWord(role string) string {
	switch role {
	case "offerer":
		return "maker"
	case "acceptor", "publisher":
		return "publisher"
	case "curator":
		return "curator"
	default:
		if role == "" {
			return "party"
		}
		return role
	}
}

func wholePercent(value any) (string, bool) {
	switch n := value.(type) {
	case float64:
		if n < 0 || n != float64(int(n)) {
			return "", false
		}
		return strconv.Itoa(int(n)), true
	case int:
		if n < 0 {
			return "", false
		}
		return strconv.Itoa(n), true
	case json.Number:
		i, err := n.Int64()
		if err != nil || i < 0 {
			return "", false
		}
		return strconv.FormatInt(i, 10), true
	default:
		return "", false
	}
}

func stateWords(state string) string {
	switch state {
	case "awaiting", "pending":
		return "Waiting"
	case "active":
		return "Active"
	case "declined":
		return "Declined"
	case "completed", "executed":
		return "Done"
	case "disputed":
		return "In dispute"
	case "revoked":
		return "Revoked"
	default:
		if state == "" {
			return "In progress"
		}
		return "In progress"
	}
}

func kindWords(kind string) string {
	switch kind {
	case "partnership":
		return "Partnership"
	case "affiliate":
		return "Affiliate"
	case "repost":
		return "Repost"
	case "swap":
		return "Swap"
	case "link_exchange":
		return "Link exchange"
	default:
		return ""
	}
}

func termsBlock(terms map[string]any) string {
	if terms == nil {
		return `<p>Standard terms, nothing extra.</p>`
	}
	var parts []string
	if disclosure, _ := terms["disclosure"].(map[string]any); disclosure != nil {
		if label, _ := disclosure["label"].(string); label != "" {
			parts = append(parts, "The disclosure says “"+label+".”")
		}
	}
	if starts, _ := terms["starts"].(string); starts != "" {
		parts = append(parts, "Starts "+starts+".")
	}
	if ends, _ := terms["ends"].(string); ends != "" {
		parts = append(parts, "Ends "+ends+".")
	}
	if categories, _ := terms["categories"].([]any); len(categories) > 0 {
		names := make([]string, 0, len(categories))
		for _, item := range categories {
			if text, _ := item.(string); text != "" {
				names = append(names, text)
			}
		}
		if len(names) > 0 {
			parts = append(parts, "Topics: "+strings.Join(names, ", ")+".")
		}
	}
	seen := map[string]bool{}
	if rows, _ := terms["obligations"].([]any); len(rows) > 0 {
		for _, item := range rows {
			row, _ := item.(map[string]any)
			action, _ := row["action"].(string)
			var sentence string
			switch action {
			case "place":
				sentence = "Includes a placement."
			case "post":
				sentence = "Includes a post."
			case "click":
				sentence = "Clicks are part of the terms."
			}
			if sentence != "" && !seen[sentence] {
				seen[sentence] = true
				parts = append(parts, sentence)
			}
		}
	}
	if len(parts) == 0 {
		return `<p>Standard terms, nothing extra.</p>`
	}
	var b strings.Builder
	for _, part := range parts {
		fmt.Fprintf(&b, `<p>%s</p>`, html.EscapeString(part))
	}
	return b.String()
}

func workLines(raw json.RawMessage) []string {
	var rows []map[string]any
	if json.Unmarshal(raw, &rows) != nil {
		return nil
	}
	var lines []string
	for _, row := range rows {
		action, _ := row["action"].(string)
		state, _ := row["state"].(string)
		what := ""
		switch action {
		case "place":
			what = "The placement"
		case "share":
			what = "The shared part"
		case "post":
			what = "The post"
		default:
			continue
		}
		switch state {
		case "", "pending", "awaiting":
			lines = append(lines, what+" is still waiting.")
		case "verified":
			lines = append(lines, what+" is verified.")
		case "claimed":
			lines = append(lines, what+" is claimed.")
		case "failed":
			lines = append(lines, what+" did not check out.")
		case "revoked":
			lines = append(lines, what+" was revoked.")
		}
	}
	return lines
}

func trackBlock(rows []ownerDealTrack) string {
	if len(rows) == 0 {
		return `<p>No tracked link yet. It appears when the deal is active.</p>`
	}
	var b strings.Builder
	for _, row := range rows {
		fmt.Fprintf(&b, `<p class="link-line"><code>%s</code><button type="button" class="copy-id" data-copy="%s">Copy link</button></p>`, html.EscapeString(row.Link), html.EscapeString(row.Link))
		if row.Clicks == 1 {
			b.WriteString(`<p>1 person opened it.</p>`)
		} else if row.Clicks > 1 {
			fmt.Fprintf(&b, `<p>%d people opened it.</p>`, row.Clicks)
		}
	}
	return b.String()
}

func receiptBlock(rows []ownerDealTrack) string {
	var found []ownerDealReceipt
	for _, row := range rows {
		if row.Receipt != nil && row.Receipt.ID != "" {
			found = append(found, *row.Receipt)
		}
	}
	if len(found) == 0 {
		return `<p data-receipt>No receipt yet. It appears after someone opens the tracked link.</p>`
	}
	var b strings.Builder
	for _, receipt := range found {
		note := "Receipt recorded."
		if receipt.Method == "link" {
			note = "Checked from the tracked link."
		}
		fmt.Fprintf(&b, `<p data-receipt>%s</p><p class="id-line"><code>%s</code><button type="button" class="copy-id" data-copy="%s">Copy</button></p>`, html.EscapeString(note), html.EscapeString(receipt.ID), html.EscapeString(receipt.ID))
	}
	return b.String()
}

func termsHavePay(terms map[string]any) bool {
	if terms == nil {
		return false
	}
	rows, _ := terms["obligations"].([]any)
	for _, item := range rows {
		row, _ := item.(map[string]any)
		if action, _ := row["action"].(string); action == "pay" {
			return true
		}
	}
	return false
}

func moneyWords(minor int64, currency string) string {
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	code := currency
	if code == "" {
		code = "USD"
	}
	return fmt.Sprintf("%s%d.%02d %s", sign, minor/100, minor%100, code)
}

func payoutBlock(view ownerDeal, conversions int64, totals []database.ORPOutcomeTotals) string {
	if view.Payout.State == "none" && !termsHavePay(view.Terms) {
		return `<p data-payout>No payout for this kind of deal.</p>`
	}
	var b strings.Builder
	switch view.Payout.State {
	case "pending":
		b.WriteString(`<p data-payout>Waiting to be paid.</p>`)
	case "paid_test":
		b.WriteString(`<p data-payout>Marked paid in test. No live money moved.</p>`)
	case "none":
		b.WriteString(`<p data-payout>No payout recorded yet.</p>`)
	default:
		b.WriteString(`<p data-payout>Payout is in progress.</p>`)
	}
	if view.Payout.Mode == "live" {
		b.WriteString(`<p data-payout-mode>Live.</p>`)
	}
	if conversions == 1 {
		b.WriteString(`<p data-conversions>1 conversion.</p>`)
	} else {
		fmt.Fprintf(&b, `<p data-conversions>%d conversions.</p>`, conversions)
	}
	if len(totals) == 0 {
		b.WriteString(`<p data-earned>Nothing earned yet.</p>`)
	} else {
		for _, total := range totals {
			fmt.Fprintf(&b, `<p data-earned>Earned %s.</p>`, html.EscapeString(moneyWords(total.EarnedMinor, total.Currency)))
		}
	}
	return b.String()
}
