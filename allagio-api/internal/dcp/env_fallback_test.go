package dcp

import "testing"

func setStdioEnv(t *testing.T, values map[string]string) {
	t.Helper()
	for _, name := range []string{
		EnvAPIURL, EnvAPIKey, EnvSiteKey,
		LegacyEnvAPIURL, LegacyEnvAPIKey, LegacyEnvSiteKey,
		OlderEnvAPIURL, OlderEnvAPIKey, OlderEnvSiteKey,
	} {
		t.Setenv(name, values[name])
	}
}

func TestClientFromEnvReadsAllagioNames(t *testing.T) {
	setStdioEnv(t, map[string]string{
		EnvAPIURL: "https://allagio.example", EnvAPIKey: "allagio-key", EnvSiteKey: "allagio-site",
		LegacyEnvAPIURL: "https://legacy.example", LegacyEnvAPIKey: "legacy-key", LegacyEnvSiteKey: "legacy-site",
		OlderEnvAPIURL: "https://older.example", OlderEnvAPIKey: "older-key", OlderEnvSiteKey: "older-site",
	})
	c := ClientFromEnv()
	if c.BaseURL != "https://allagio.example" || c.MakerKey != "allagio-key" || c.SiteKey != "allagio-site" {
		t.Fatalf("ALLAGIO_* must win: %q %q %q", c.BaseURL, c.MakerKey, c.SiteKey)
	}
}

func TestClientFromEnvFallsBackToDistributoorNames(t *testing.T) {
	setStdioEnv(t, map[string]string{
		OlderEnvAPIURL: "https://older.example", OlderEnvAPIKey: "older-key", OlderEnvSiteKey: "older-site",
	})
	c := ClientFromEnv()
	if c.BaseURL != "https://older.example" || c.MakerKey != "older-key" || c.SiteKey != "older-site" {
		t.Fatalf("DISTRIBUTOOR_* fallback: %q %q %q", c.BaseURL, c.MakerKey, c.SiteKey)
	}
}

func TestClientFromEnvPrefersOfferRailsOverDistributoor(t *testing.T) {
	setStdioEnv(t, map[string]string{
		LegacyEnvAPIURL: "https://legacy.example", LegacyEnvAPIKey: "legacy-key", LegacyEnvSiteKey: "legacy-site",
		OlderEnvAPIURL: "https://older.example", OlderEnvAPIKey: "older-key", OlderEnvSiteKey: "older-site",
	})
	c := ClientFromEnv()
	if c.BaseURL != "https://legacy.example" || c.MakerKey != "legacy-key" || c.SiteKey != "legacy-site" {
		t.Fatalf("OFFERRAILS_* fallback: %q %q %q", c.BaseURL, c.MakerKey, c.SiteKey)
	}
}

func TestClientFromEnvDefaultsToLocalhost(t *testing.T) {
	setStdioEnv(t, nil)
	if c := ClientFromEnv(); c.BaseURL != "http://localhost:8080" {
		t.Fatalf("default %q", c.BaseURL)
	}
}
