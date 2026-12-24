package orp

import (
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	SlotKind     = "app.slot"
	maxCardTitle = 80
	maxCardText  = 160
)

// TradePlace is one placement a side owes in a trade.
type TradePlace struct {
	Obligation  string
	SpaceID     string
	Destination string
	Title, Text string
	Due         time.Time
	Keep        time.Duration
	Slot        bool

	raw  map[string]any
	path string
}

// TradePlaces lists the placements in deal order, by role. It is false unless
// both roles owe at least one, because only then do two sides trade places.
func TradePlaces(terms map[string]any) (map[string][]TradePlace, bool) {
	raw, _ := terms["obligations"].([]any)
	sides := map[string][]TradePlace{}
	for i, item := range raw {
		obj, _ := item.(map[string]any)
		by, _ := obj["by"].(string)
		if obj["action"] != "place" || (by != "offerer" && by != "acceptor") {
			continue
		}
		space, _ := obj["space"].(map[string]any)
		content, _ := obj["content"].(map[string]any)
		copy, _ := content["copy"].(string)
		place := TradePlace{raw: obj, path: "/terms/obligations/" + itoa(i)}
		place.Obligation, _ = obj["id"].(string)
		place.SpaceID, _ = space["id"].(string)
		place.Destination, _ = obj["destination"].(string)
		title, text, _ := strings.Cut(strings.TrimSpace(copy), "\n")
		place.Title, place.Text = strings.TrimSpace(title), strings.TrimSpace(text)
		kinds, _ := space["kinds"].([]any)
		for _, kind := range kinds {
			place.Slot = place.Slot || kind == SlotKind
		}
		sides[by] = append(sides[by], place)
	}
	return sides, len(sides["offerer"]) > 0 && len(sides["acceptor"]) > 0
}

// Field points at one key of the placement, for a refusal.
func (p TradePlace) Field(key string) string {
	return p.path + "/" + key
}

// Schedule checks what a trade needs beyond valid terms and fills the dates.
// This host proves a slot and the public page proves a mention, so a click
// never does.
func (p *TradePlace) Schedule(starts time.Time) (Problem, bool) {
	content, _ := p.raw["content"].(map[string]any)
	due, _ := p.raw["due"].(string)
	keep, _ := p.raw["keep"].(string)
	var ok bool
	if p.Due, ok = deadline(due, starts); !ok || !p.Due.After(starts) {
		return Invalid("Each placement in a trade needs a deadline after the start.", p.Field("due")), true
	}
	if p.Keep, ok = ParseISODuration(keep); !ok || p.Keep <= 0 {
		return Invalid("Each placement in a trade needs a period it stays up.", p.Field("keep")), true
	}
	if target, err := url.Parse(p.Destination); err != nil || target.Scheme != "https" || target.Host == "" {
		return Invalid("Each placement in a trade needs an https destination.", p.Field("destination")), true
	}
	method := "proof_url"
	if p.Slot {
		method = "platform_check"
	}
	if proof, _ := p.raw["proof"].([]any); len(proof) != 1 || proof[0] != method {
		return Invalid("In a trade, a slot is proved by platform_check alone and a mention by proof_url alone.", p.Field("proof")), true
	}
	if !p.Slot {
		return Problem{}, false
	}
	if content["direct"] != true {
		return Invalid("A slot links straight to the destination. Set content.direct to true.", p.Field("content/direct")), true
	}
	if p.Title == "" || utf8.RuneCountInString(p.Title) > maxCardTitle || utf8.RuneCountInString(p.Text) > maxCardText {
		return Invalid("A slot needs content.copy: a title of up to 80 characters, then a new line and up to 160 characters of text.", p.Field("content/copy")), true
	}
	return Problem{}, false
}

func deadline(value string, from time.Time) (time.Time, bool) {
	if at, err := time.Parse(time.RFC3339, value); err == nil {
		return at, true
	}
	length, ok := ParseISODuration(value)
	return from.Add(length), ok
}

// SlotLabel is the label a slot always shows. The parties choose words, not
// whether the card says that it is advertising.
func SlotLabel(terms map[string]any) string {
	label := DisclosureLabel(terms)
	switch {
	case label == "":
		return "Advertising"
	case strings.Contains(strings.ToLower(label), "advertis"):
		return label
	}
	return "Advertising · " + label
}
