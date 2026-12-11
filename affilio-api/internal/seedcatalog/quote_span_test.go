package seedcatalog

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"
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
		// .page, not .txt: these are the other company's rendered page, and the
		// public-copy walk reads .txt as our own copy.
		page, err := os.ReadFile("testdata/excluded-pages/" + row.ID + ".page")
		if err != nil {
			t.Fatalf("%s: %v", row.ID, err)
		}
		if row.Source == "" {
			t.Fatalf("%s has no source_url", row.ID)
		}
		if !QuoteSpanOnPage(string(page), row.Quote) {
			t.Fatalf("%s quote is not one span of %s: %q", row.ID, row.Source, row.Quote)
		}
		if row.Quote2 != "" && !QuoteSpanOnPage(string(page), row.Quote2) {
			t.Fatalf("%s quote_2 is not one span of %s: %q", row.ID, row.Source, row.Quote2)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if n != 12 {
		t.Fatalf("excluded file has %d rows, want 12", n)
	}
}
