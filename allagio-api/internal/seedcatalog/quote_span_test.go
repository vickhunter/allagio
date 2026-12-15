package seedcatalog

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestQuoteSpanRejectsAJoinedQuote(t *testing.T) {
	page := "1. Share your referral link\n\nYNAB subscribers can access their unique link on all platforms. Look for the gift icon!\n\n3. Your friend subscribes\n\nYou'll both earn a free month of YNAB when friends subscribe."
	single := "You'll both earn a free month of YNAB when friends subscribe."
	joined := single + " YNAB subscribers can access their unique link on all platforms."
	if !QuoteSpanOnPage(page, single) {
		t.Fatal("a sentence that appears on the page was rejected")
	}
	if QuoteSpanOnPage(page, joined) {
		t.Fatal("a quote joined from two steps was accepted")
	}

	contiguous := "Every paid Visme user gets a unique referral link.\n\nWhen someone signs up through your link and upgrades, they get one free month on their subscription, and you earn free subscription time!"
	withBreak := "Every paid Visme user gets a unique referral link. When someone signs up through your link and upgrades, they get one free month on their subscription, and you earn free subscription time!"
	if !QuoteSpanOnPage(contiguous, withBreak) {
		t.Fatal("two sentences that sit next to each other were rejected")
	}
	later := withBreak + " The program is open to paying users on Starter, Pro, and Team plans."
	pageWithLater := contiguous + "\n\nThere is no cap on how many people you can invite!\n\nThe program is open to paying users on Starter, Pro, and Team plans."
	if QuoteSpanOnPage(pageWithLater, later) {
		t.Fatal("a sentence from a later paragraph was accepted as part of the same span")
	}
}

func TestExcludedReferralQuotesAreSingleSpans(t *testing.T) {
	f, err := os.Open(findRepoFile(t, "catalog/excluded-user-referral.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	n := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var row struct {
			ID     string `json:"id"`
			Quote  string `json:"quote"`
			Quote2 string `json:"quote_2"`
			Source string `json:"source_url"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		n++
		if row.Source == "" {
			t.Fatalf("%s has no source_url", row.ID)
		}
		source, fetched, quoteExcerpt, quote2Excerpt := readExclusionExcerpt(t, row.ID)
		if source != row.Source {
			t.Fatalf("%s excerpt source %q, want %q", row.ID, source, row.Source)
		}
		if _, err := time.Parse("2006-01-02", fetched); err != nil {
			t.Fatalf("%s fetched date: %v", row.ID, err)
		}
		if utf8.RuneCountInString(quoteExcerpt) > 400 {
			t.Fatalf("%s quote excerpt is %d chars", row.ID, utf8.RuneCountInString(quoteExcerpt))
		}
		if !QuoteSpanOnPage(quoteExcerpt, row.Quote) {
			t.Fatalf("%s quote is not one span of its excerpt from %s: %q", row.ID, row.Source, row.Quote)
		}
		if row.Quote2 == "" {
			if quote2Excerpt != "" {
				t.Fatalf("%s has a quote_2 excerpt and no quote_2", row.ID)
			}
			continue
		}
		if utf8.RuneCountInString(quote2Excerpt) > 400 {
			t.Fatalf("%s quote_2 excerpt is %d chars", row.ID, utf8.RuneCountInString(quote2Excerpt))
		}
		if !QuoteSpanOnPage(quote2Excerpt, row.Quote2) {
			t.Fatalf("%s quote_2 is not one span of its excerpt from %s: %q", row.ID, row.Source, row.Quote2)
		}
		joined := row.Quote + " " + row.Quote2
		if QuoteSpanOnPage(quoteExcerpt, joined) || QuoteSpanOnPage(quote2Excerpt, joined) {
			t.Fatalf("%s joined quote is one span of an excerpt", row.ID)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if n != 12 {
		t.Fatalf("excluded file has %d rows, want 12", n)
	}
}

// readExclusionExcerpt reads the short fixture for one excluded row.
// The file is the paragraph or list item that holds each quote, the source
// URL, and the fetch date. It is scanned as text with the rest of the tree.
func readExclusionExcerpt(t *testing.T, id string) (source, fetched, quoteExcerpt, quote2Excerpt string) {
	t.Helper()
	body, err := os.ReadFile("testdata/excluded-pages/" + id + ".txt")
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	text := string(body)
	source, text, ok := cutExcerptField(text, "source: ")
	if !ok {
		t.Fatalf("%s excerpt has no source", id)
	}
	fetched, text, ok = cutExcerptField(text, "fetched: ")
	if !ok {
		t.Fatalf("%s excerpt has no fetched date", id)
	}
	quoteExcerpt, quote2Excerpt, ok = splitExcerptQuotes(text)
	if !ok || strings.TrimSpace(quoteExcerpt) == "" {
		t.Fatalf("%s excerpt has no quote section", id)
	}
	return strings.TrimSpace(source), strings.TrimSpace(fetched), strings.TrimSpace(quoteExcerpt), strings.TrimSpace(quote2Excerpt)
}

func cutExcerptField(text, prefix string) (value, rest string, ok bool) {
	line, rest, found := strings.Cut(text, "\n")
	if !found || !strings.HasPrefix(line, prefix) {
		return "", "", false
	}
	return strings.TrimPrefix(line, prefix), rest, true
}

func splitExcerptQuotes(text string) (quote, quote2 string, ok bool) {
	const q1 = "\nquote:\n"
	const q2 = "\nquote_2:\n"
	if !strings.HasPrefix(text, "\nquote:\n") && !strings.Contains(text, q1) {
		return "", "", false
	}
	_, after, found := strings.Cut(text, q1)
	if !found {
		return "", "", false
	}
	if before, after2, found := strings.Cut(after, q2); found {
		return before, after2, true
	}
	return after, "", true
}
