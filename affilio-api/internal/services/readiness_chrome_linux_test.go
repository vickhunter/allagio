package services

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestReadinessLocalChrome(t *testing.T) {
	path := os.Getenv("ALLAGIO_READINESS_CHROME")
	if path == "" {
		t.Skip("no local Chromium binary configured")
	}
	server := readinessSPAFixture(t)
	probe := publicSPATestEngine(server)
	r := &readinessChrome{binary: path, probe: *probe}
	body, err := r.Render(context.Background(), "https://example.com/")
	if err != nil || !strings.Contains(body, "<button>Buy now</button>") {
		t.Fatalf("render checkout: %v", err)
	}
}
