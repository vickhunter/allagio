package orp

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	wholeWordRunes     = 3
	wordStartStrength  = 0.8
	insideWordStrength = 0.5
)

// fillers are words that carry no topic. The short ones cover the languages
// drafts are most often written in, because a short word matches so easily.
var fillers = wordSet(`
	about after also back because been before best both could does done each every from good have here into just keep
	know like looking make many more most much need only other over really some someone such than that their them then
	there these they thing things this those today very want wants week well were what when where which while will
	with without would your
	am an and any are as at be but by can did do etc few for get got had has he her him his how if in is it its let
	may me my new no nor not now of off on one or our out own per she so the to too two up us was way we who why yes
	yet you all don ll re ve
	al che con da dei del di è ed gli ha ho i il io la le lo ma mi ne nei nel non per più se si su sul te ti tra tu un
	una uno vi
	de el en es las los más muy por que ser sin sus
	au aux ce ces des du est et eux ils les mes ne nos ont ou par pas qui sa ses son sur toi une vos
	das dem den der die ein er für ich ihr im ist man mit sie um und uns von vor wir zu zum zur
	ao com dos em eu foi mas na nas nos os são seu sua um uma`)

// broad are words that name any product. Few listings use them, but a listing
// that does fits no better than one that names the topic.
var broad = wordSet("app application platform product service software solution suite system tool")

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
		if s.strength(word) > 0 {
			found = append(found, word)
		}
	}
	return found
}

// strength is 1 for a whole word, singular or plural, and less for a long word
// that starts another one or sits inside it. A short word has to be whole, so that "ai" does not
// match "email".
func (s searchText) strength(word string) float64 {
	one := singular(word)
	if s.words[word] || s.words[word+"s"] || s.words[one] {
		return 1
	}
	if utf8.RuneCountInString(one) <= wholeWordRunes || !strings.Contains(s.text, one) {
		return 0
	}
	for listed := range s.words {
		if strings.HasPrefix(listed, one) {
			return wordStartStrength
		}
	}
	return insideWordStrength
}

func singular(word string) string {
	short := strings.TrimSuffix(word, "s")
	if utf8.RuneCountInString(short) < wholeWordRunes || fillers[short] {
		return word
	}
	return short
}

func matchWords(text string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, word := range splitWords(strings.ToLower(text)) {
		if seen[word] || fillers[word] || (utf8.RuneCountInString(word) < 2 && word != "x") {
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
