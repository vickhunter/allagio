package handlers

import "context"

// Test binaries never dial a third-party site. Production defaults live in
// the non-test files; these fakes replace them for every handlers test.
func init() {
	fetchMerchantPage = func(context.Context, string) merchantPage {
		return merchantPage{Err: "fixture required"}
	}
	landingReachable = func(string) bool { return true }
	readPublisherHome = func(context.Context, string) (string, bool) { return "", false }
}
