package handlers

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"affilio-api/internal/services"
)

// outboundClient calls an address a user gave. Private and internal addresses
// are refused at dial time, redirects included, unless the server itself runs
// on a loopback origin.
func outboundClient(baseURL string, timeout time.Duration) *http.Client {
	if loopbackOrigin(baseURL) {
		return &http.Client{Timeout: timeout}
	}
	return services.NewPublicHTTPClient(timeout)
}

func loopbackOrigin(baseURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	return err == nil && localPublisherHost(strings.ToLower(parsed.Host))
}
