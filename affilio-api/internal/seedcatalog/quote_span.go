package seedcatalog

import "strings"

// QuoteSpanOnPage reports whether quote is one contiguous span of page.
// Runs of whitespace collapse to a single space, and zero-width characters
// are dropped. A sentence break passes when those sentences sit next to each
// other on the page. Text joined from separate parts of the page does not.
func QuoteSpanOnPage(page, quote string) bool {
	quote = collapseQuoteSpan(quote)
	if quote == "" {
		return false
	}
	return strings.Contains(collapseQuoteSpan(page), quote)
}

func collapseQuoteSpan(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '\u200b', '\u200c', '\u200d', '\ufeff', '\u2060':
			return -1
		default:
			return r
		}
	}, s)
	return strings.Join(strings.Fields(s), " ")
}
