package preview

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBotChallengeInterstitialIsUnreadable(t *testing.T) {
	raw := `<html><head><title>One moment, please…</title></head><body><main><p>Please wait while your request is being verified…</p></main></body></html>`
	if _, err := pageFromHTML(raw); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("pageFromHTML anti-bot interstitial error = %v, want %v", err, ErrUnreadable)
	}
}

func TestBotChallengeHeadingAndMessageIsUnreadable(t *testing.T) {
	raw := `<html><head><title>One moment, please…</title></head><body><main><h1>One moment, please…</h1><p>Please wait while your request is being verified…</p></main></body></html>`
	if _, err := pageFromHTML(raw); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("pageFromHTML anti-bot interstitial error = %v, want %v", err, ErrUnreadable)
	}
}

func TestArticleMentioningVerificationIsReadable(t *testing.T) {
	raw := `<html><head><title>How request verification works</title><meta property="og:type" content="article"></head><body><article><p>Please wait while your request is being verified is a bad loading message. This article explains better copy for public pages and gives enough detail to stand as real article text.</p></article></body></html>`
	if _, err := pageFromHTML(raw); err != nil {
		t.Fatalf("pageFromHTML article error = %v", err)
	}
}

func TestArticleTitledJustAMomentIsReadable(t *testing.T) {
	raw := `<html><head><title>Just a moment</title><meta property="og:type" content="article"></head><body><article><p>This complete article explains why pause matters in negotiation. It has enough real article text to be useful preview copy for readers.</p></article></body></html>`
	if _, err := pageFromHTML(raw); err != nil {
		t.Fatalf("pageFromHTML full article titled Just a moment error = %v", err)
	}
}

func TestShortPostQuotingBrowserCheckIsReadable(t *testing.T) {
	raw := `<html><head><title>Microcopy note</title><meta property="og:type" content="article"></head><body><article><p>Bad loading copy often says checking your browser when it should explain the wait.</p></article></body></html>`
	if _, err := pageFromHTML(raw); err != nil {
		t.Fatalf("pageFromHTML short post quoting browser check error = %v", err)
	}
}

func TestBlogPreviewTextMetaPreference(t *testing.T) {
	tests := []struct {
		name string
		head string
		want string
	}{
		{
			name: "meta description without og description",
			head: `<meta name="description" content="Meta description wins when no Open Graph description exists.">`,
			want: "Meta description wins when no Open Graph description exists.",
		},
		{
			name: "og description beats meta description",
			head: `<meta property="og:description" content="Open Graph description."><meta name="description" content="Meta description.">`,
			want: "Open Graph description.",
		},
		{
			name: "whitespace only og description falls back to meta",
			head: `<meta property="og:description" content="   "><meta name="description" content="Meta description after blank Open Graph.">`,
			want: "Meta description after blank Open Graph.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := `<html><head><meta property="og:type" content="article">` + tt.head + `</head><body><article><p>Body paragraph.</p></article></body></html>`
			if got := blogPreviewText(raw); got != tt.want {
				t.Fatalf("blogPreviewText() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBlogPreviewTextReturnsFirstNonEmptyArticleParagraphEvenWhenShort(t *testing.T) {
	raw := `<html><head><meta property="og:type" content="article"></head><body><article><p></p><p>Yes.</p><p>A much later paragraph with enough words to satisfy the old minimum.</p></article></body></html>`
	if got := blogPreviewText(raw); got != "Yes." {
		t.Fatalf("blogPreviewText() = %q, want %q", got, "Yes.")
	}
}

func TestBlogPreviewTextScopesParagraphFallback(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "article beats content outside it",
			body: `<p>An outside paragraph with enough words to win the old document-wide scan.</p><article><p>Inside article.</p></article>`,
			want: "Inside article.",
		},
		{
			name: "main beats content outside it",
			body: `<p>An outside paragraph with enough words to win the old document-wide scan.</p><main><p>Inside main.</p></main>`,
			want: "Inside main.",
		},
		{
			name: "role main beats content outside it",
			body: `<p>An outside paragraph with enough words to win the old document-wide scan.</p><div role="main"><p>Inside role main.</p></div>`,
			want: "Inside role main.",
		},
		{
			name: "body is the final fallback",
			body: `<div><p>Body paragraph.</p></div>`,
			want: "Body paragraph.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := `<html><head><meta property="og:type" content="article"></head><body>` + tt.body + `</body></html>`
			if got := blogPreviewText(raw); got != tt.want {
				t.Fatalf("blogPreviewText() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBlogPreviewTextIgnoresChromeBeforeArticle(t *testing.T) {
	raw := `<html><head><meta property="og:type" content="article"></head><body>
<div class="cookie-notice"><p>Cookie notice copy with enough words to satisfy the old minimum.</p></div>
<div class="newsletter-signup"><p>Newsletter copy with enough words to satisfy the old minimum.</p></div>
<section class="related-posts"><p>Related posts copy with enough words to satisfy the old minimum.</p></section>
<section class="comments"><p>Comments copy with enough words to satisfy the old minimum.</p></section>
<template><p>Template copy with enough words to satisfy the old minimum.</p></template>
<noscript><p>Noscript copy with enough words to satisfy the old minimum.</p></noscript>
<article><p>Article answer.</p></article>
</body></html>`
	if got := blogPreviewText(raw); got != "Article answer." {
		t.Fatalf("blogPreviewText() = %q, want %q", got, "Article answer.")
	}
}

func TestBlogPreviewTextOmittedParagraphEndInsideNavDoesNotSwallowArticle(t *testing.T) {
	raw := `<html><head><meta property="og:type" content="article"></head><body><nav><p>Navigation only</nav><article><p>Recovered article paragraph.</p></article></body></html>`
	if got := blogPreviewText(raw); got != "Recovered article paragraph." {
		t.Fatalf("blogPreviewText() = %q, want %q", got, "Recovered article paragraph.")
	}
}

func TestBlogPreviewTextDoesNotTreatProtocolAsTOC(t *testing.T) {
	raw := `<html><head><meta property="og:type" content="article"></head><body><article><div class="protocol-notes"><p>Protocol notes belong in the article.</p></div></article></body></html>`
	if got := blogPreviewText(raw); got != "Protocol notes belong in the article." {
		t.Fatalf("blogPreviewText() = %q, want %q", got, "Protocol notes belong in the article.")
	}
}

func TestBlogPreviewTextRemovesDateAndBylineByElement(t *testing.T) {
	raw := `<html><head><meta property="og:type" content="article"></head><body><article><p><time datetime="2026-11-27">27 Nov 2026</time> . </p><p class="post-meta">27 Nov 2026</p><div class="byline"><p>By Ada Lovelace</p></div><p>Real article paragraph.</p></article></body></html>`
	if got := blogPreviewText(raw); got != "Real article paragraph." {
		t.Fatalf("blogPreviewText() = %q, want %q", got, "Real article paragraph.")
	}
}

func TestBlogPreviewTextKeepsInlineTimeInSentence(t *testing.T) {
	raw := `<html><head><meta property="og:type" content="article"></head><body><article><p>On <time datetime="2026-11-27">27 Nov</time> we launched the notebook.</p></article></body></html>`
	want := "On 27 Nov we launched the notebook."
	if got := blogPreviewText(raw); got != want {
		t.Fatalf("blogPreviewText() = %q, want %q", got, want)
	}
}

func TestCapPreviewTextHardCutDoesNotSplitRunes(t *testing.T) {
	got := capPreviewText(strings.Repeat("\u754c", 300), 280)
	want := strings.Repeat("\u754c", 279) + "…"
	if got != want {
		t.Fatalf("capPreviewText() = %q (%d runes), want %q (%d runes)", got, len([]rune(got)), want, len([]rune(want)))
	}
	if len([]rune(got)) > 280 || !utf8.ValidString(got) {
		t.Fatalf("capPreviewText() = %q (%d runes), valid UTF-8 %v", got, len([]rune(got)), utf8.ValidString(got))
	}
}

func TestChromeClassTokenBoundaries(t *testing.T) {
	for _, token := range []string{
		"toc", "table-of-contents", "wp-block-table-of-contents", "post-meta", "entry-meta", "share", "byline", "reading-progress",
		"cookie-notice", "newsletter-signup", "related-posts", "comments",
	} {
		if !chromeClassToken(token) {
			t.Errorf("chromeClassToken(%q) = false, want true", token)
		}
	}
	for _, token := range []string{"protocol-notes", "metadataish", "custommeta", "progressive"} {
		if chromeClassToken(token) {
			t.Errorf("chromeClassToken(%q) = true, want false", token)
		}
	}
}
