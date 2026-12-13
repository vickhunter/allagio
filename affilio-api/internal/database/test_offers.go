package database

import (
	"errors"
	"regexp"
)

// Match the literal marker as a token: TEST, [TEST], and TEST- all work,
// while "Test automation" and "CONTEST" remain ordinary titles.
const testTitlePattern = `(^|[^A-Za-z0-9])TEST([^A-Za-z0-9]|$)`

var testOfferTitle = regexp.MustCompile(testTitlePattern)

var ErrTestOfferMode = errors.New("TEST offers can only be listed in server test mode")
var ErrTestOfferRename = errors.New("a listed offer's TEST marker cannot be added or removed")

func IsTestOfferTitle(title string) bool { return testOfferTitle.MatchString(title) }

func (d *DB) WithoutTestOffers() *DB {
	copy := *d
	copy.TestOffers = false
	return &copy
}
