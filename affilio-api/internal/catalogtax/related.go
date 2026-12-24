package catalogtax

import (
	"strings"
	"unicode"
)

var relatedGroups = [][]string{
	{"ai-video", "ai-image", "design", "creator-tools"},
	{"dev-tools", "hosting-cloud", "website-builders"},
	{"email-newsletter", "marketing-seo", "analytics", "crm-sales"},
	{"ai-agents-automation", "productivity-notes"},
}

var categoryAliases = map[string][]string{
	"ai-video":             {"video editing", "video editor"},
	"ai-image":             {"image generation"},
	"creator-tools":        {"content creation"},
	"dev-tools":            {"developer tools", "coding tools"},
	"hosting-cloud":        {"web hosting", "cloud hosting"},
	"website-builders":     {"website builder", "site builder"},
	"email-newsletter":     {"email marketing", "newsletter", "newsletters"},
	"marketing-seo":        {"seo", "search engine optimization"},
	"analytics":            {"web analytics"},
	"crm-sales":            {"crm", "customer relationship management"},
	"ai-agents-automation": {"workflow automation"},
	"productivity-notes":   {"note taking"},
}

func topicWords(text string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}), " ")
}

// TopicCategories recognizes aliases at word boundaries.
func TopicCategories(text string) []string {
	return matchTopicCategories(text, true)
}

// ResolveCategory recognizes a single category slug, label, or alias.
func ResolveCategory(text string) string {
	if matches := matchTopicCategories(text, false); len(matches) == 1 {
		return matches[0]
	}
	return ""
}

func matchTopicCategories(text string, withinText bool) []string {
	words := " " + topicWords(text) + " "
	var out []string
	for _, cat := range All() {
		aliases := append([]string{cat.Slug, cat.Label}, categoryAliases[cat.Slug]...)
		for _, alias := range aliases {
			topic := " " + topicWords(alias) + " "
			if words == topic || (withinText && strings.Contains(words, topic)) {
				out = append(out, cat.Slug)
				break
			}
		}
	}
	return out
}

func RelatedCategories(category string) []string {
	var out []string
	for _, group := range relatedGroups {
		for _, member := range group {
			if member != category {
				continue
			}
			for _, related := range group {
				if related != category {
					out = append(out, related)
				}
			}
			return out
		}
	}
	return out
}
