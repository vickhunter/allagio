package orp

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const wholeWordRunes = 3

// shortFillers are words of up to three letters that carry no topic, in the
// languages drafts are most often written in. Longer words always count.
var shortFillers = wordSet(`
	am an and any are as at be but by can did do etc few for get got had has he her him his how if in is it its let
	may me my new no nor not now of off on one or our out own per she so the to too two up us was way we who why yes
	yet you all don ll re ve
	al che con da dei del di è ed gli ha ho i il io la le lo ma mi ne nei nel non per più se si su sul te ti tra tu un
	una uno vi
	de el en es las los más muy por que ser sin sus
	au aux ce ces des du est et eux ils les mes ne nos ont ou par pas qui sa ses son sur toi une vos
	das dem den der die ein er für ich ihr im ist man mit sie um und uns von vor wir zu zum zur
	ao com dos em eu foi mas na nas nos os são seu sua um uma`)

// spaceKindWords are the plain words people use for each kind of space.
var spaceKindWords = map[string]string{
	"web.article":          "blog post website",
	"web.page":             "website site",
	"newsletter.issue":     "email",
	"newsletter.dedicated": "email",
	"video.description":    "youtube",
	"video.segment":        "youtube",
	"audio.segment":        "podcast",
	"audio.notes":          "podcast",
	"app.slot":             "ad banner",
}

// searchText is the text of one listing, ready to be compared with a request.
type searchText struct {
	text  string
	words map[string]bool
}

func newSearchText(parts ...string) searchText {
	text := strings.ToLower(strings.Join(parts, " "))
	return searchText{text: text, words: wordSet(strings.Join(splitWords(text), " "))}
}

// matching returns the words that the listing contains, in request order.
func (s searchText) matching(words []string) []string {
	var found []string
	for _, word := range words {
		if s.has(word) || s.has(singular(word)) {
			found = append(found, word)
		}
	}
	return found
}

// has finds a long word anywhere, and a short one only as a whole word, so
// that "ai" does not match "email".
func (s searchText) has(word string) bool {
	if utf8.RuneCountInString(word) > wholeWordRunes {
		return strings.Contains(s.text, word)
	}
	return s.words[word] || s.words[word+"s"]
}

func singular(word string) string {
	short := strings.TrimSuffix(word, "s")
	if utf8.RuneCountInString(short) < wholeWordRunes || shortFillers[short] {
		return word
	}
	return short
}

func matchWords(text string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, word := range splitWords(strings.ToLower(text)) {
		if seen[word] || shortFillers[word] || (utf8.RuneCountInString(word) < 2 && word != "x") {
			continue
		}
		seen[word] = true
		out = append(out, word)
	}
	return out
}

func splitWords(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func wordSet(text string) map[string]bool {
	set := map[string]bool{}
	for _, word := range strings.Fields(text) {
		set[word] = true
	}
	return set
}

// ScoreSpace compares a listed space with a request. An empty request matches
// every space.
func ScoreSpace(space map[string]any, text string) (score int, reason string, ok bool) {
	if strings.TrimSpace(text) == "" {
		return 60, "Listed space.", true
	}
	found := newSearchText(spaceText(space)).matching(matchWords(text))
	if len(found) == 0 {
		return 0, "", false
	}
	reason = "Space text matches: " + strings.Join(found, ", ") + "."
	return min(60+len(found)*10, 90), clipRunes(reason, 200), true
}

func spaceText(space map[string]any) string {
	kind, _ := space["kind"].(string)
	title, _ := space["title"].(string)
	platform, _ := space["platform"].(string)
	parts := []string{title, platform, kind, spaceKindWords[kind]}
	return strings.Join(append(parts, stringItems(space["topics"])...), " ")
}

func stringItems(value any) []string {
	list, _ := value.([]any)
	out := make([]string, 0, len(list))
	for _, item := range list {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}
	return out
}

// SortByFit puts the best fit first and keeps the given order between equals.
func SortByFit(items []any) {
	sort.SliceStable(items, func(i, j int) bool {
		return fitScore(items[i]) > fitScore(items[j])
	})
}

func fitScore(item any) int {
	obj, _ := item.(map[string]any)
	fit, _ := obj["fit"].(map[string]any)
	score, _ := fit["score"].(int)
	return score
}
