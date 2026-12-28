package services

import (
	"regexp"
	"strings"
)

const (
	draftPrice   = `\p{Sc}\s?\d+(?:[.,]\d+)*|\b\d{7,}[.,]\d{1,2}\b`
	draftDate    = `\b(?:\d{4}[-/]\d{1,2}[-/]\d{1,2}|\d{1,2}[-/]\d{1,2}[-/]\d{4})\b`
	draftVersion = `(?i:\bv(?:ersion)?\s*\d+(?:\.\d+)+)|\b\d+(?:\.\d+){2,}\b`
	localPhone   = `\b\d{3}[\s.\-]\d{4}\b`
	shortOrder   = `(?i:\border\s*#?\s*)` + localPhone
)

// Draft personal data is removed before matching and before the hash is
// stored. The original draft is not written to the database, a log, or the
// response. What may be stored is the SHA-256 of the stripped text and the
// keywords that overlapped an offer.
var (
	draftEmail = regexp.MustCompile(`(?i)[a-z0-9][a-z0-9._%+\-]{0,64}@[a-z0-9][a-z0-9.\-]{0,253}\.[a-z]{2,24}`)
	// A dotted 3-3-4 phone takes precedence over an unlabelled version.
	// Keep other numbers whole so a phone cannot match part of one.
	draftPhone = regexp.MustCompile(`\b\d{3}\.\d{3}\.\d{4}\b|` +
		`(?P<keep>` + draftPrice + `|` + draftDate + `|` + draftVersion + `|` + shortOrder + `)|` +
		`\+\d(?:[\s.\-()/]{0,2}\d){6,}|\(?\b\d(?:[\s.\-()/]{0,2}\d){8,}\b|` + localPhone)
	draftHandle = regexp.MustCompile(`(^|[^A-Za-z0-9_])@[A-Za-z0-9_]{1,30}\b`)
)

// StripDraftPII removes email addresses, @handles, and phone numbers.
// The remaining text is what the scorer sees. Handles are removed after
// emails so the address's @ is not left behind as a handle.
func StripDraftPII(text string) string {
	text = draftEmail.ReplaceAllString(text, " ")
	text = draftHandle.ReplaceAllString(text, "${1} ")
	text = draftPhone.ReplaceAllString(text, "$keep")
	return strings.Join(strings.Fields(text), " ")
}
