package config

import "testing"

func TestLoadModeRefusesAnyOtherHostOrEnv(t *testing.T) {
	ok := Config{
		LoadMode:          true,
		Host:              "127.0.0.1",
		GinMode:           "debug",
		DatabaseURL:       "postgresql://affilio:password@127.0.0.1:5432/affilio_d182?sslmode=disable",
		LoadFixtureOrigin: "http://127.0.0.1:18083",
	}
	if err := ok.ValidateLoadMode(); err != nil {
		t.Fatalf("loopback non-release config should start: %v", err)
	}
	localhost := ok
	localhost.Host = "localhost"
	localhost.DatabaseURL = "host=localhost port=5432"
	if err := localhost.ValidateLoadMode(); err != nil {
		t.Fatalf("localhost should start: %v", err)
	}
	v6 := ok
	v6.Host = "::1"
	v6.LoadFixtureOrigin = "http://[::1]:18083"
	if err := v6.ValidateLoadMode(); err != nil {
		t.Fatalf("::1 should start: %v", err)
	}
	off := Config{}
	if err := off.ValidateLoadMode(); err != nil {
		t.Fatalf("load mode off should start: %v", err)
	}

	refused := []Config{
		{LoadMode: true, Host: "", GinMode: "debug", DatabaseURL: ok.DatabaseURL, LoadFixtureOrigin: ok.LoadFixtureOrigin},
		{LoadMode: true, Host: "0.0.0.0", GinMode: "debug", DatabaseURL: ok.DatabaseURL, LoadFixtureOrigin: ok.LoadFixtureOrigin},
		{LoadMode: true, Host: "192.168.1.2", GinMode: "debug", DatabaseURL: ok.DatabaseURL, LoadFixtureOrigin: ok.LoadFixtureOrigin},
		{LoadMode: true, Host: "127.0.0.1", GinMode: "release", DatabaseURL: ok.DatabaseURL, LoadFixtureOrigin: ok.LoadFixtureOrigin},
		{LoadMode: true, Host: "127.0.0.1", GinMode: "debug", Render: true, DatabaseURL: ok.DatabaseURL, LoadFixtureOrigin: ok.LoadFixtureOrigin},
		{LoadMode: true, Host: "127.0.0.1", GinMode: "debug", TrustedPlatform: "CF-Connecting-IP", DatabaseURL: ok.DatabaseURL, LoadFixtureOrigin: ok.LoadFixtureOrigin},
		{LoadMode: true, Host: "127.0.0.1", GinMode: "debug", PublicBaseURL: "https://allagio.dev", DatabaseURL: ok.DatabaseURL, LoadFixtureOrigin: ok.LoadFixtureOrigin},
		{LoadMode: true, Host: "127.0.0.1", GinMode: "debug", DatabaseURL: "postgresql://affilio:password@ep.neon.tech:5432/affilio", LoadFixtureOrigin: ok.LoadFixtureOrigin},
		{LoadMode: true, Host: "127.0.0.1", GinMode: "debug", DatabaseURL: ok.DatabaseURL, LoadFixtureOrigin: "https://example.com"},
		{LoadMode: true, Host: "127.0.0.1", GinMode: "debug", DatabaseURL: ok.DatabaseURL, LoadFixtureOrigin: "http://127.0.0.1"},
		{LoadMode: true, Host: "127.0.0.1", GinMode: "debug", DatabaseURL: ok.DatabaseURL, LoadFixtureOrigin: "http://localhost:18083"},
		{LoadMode: false, LoadFixtureOrigin: ok.LoadFixtureOrigin},
	}
	for _, cfg := range refused {
		if err := cfg.ValidateLoadMode(); err == nil {
			t.Fatalf("config %#v must refuse to start", cfg)
		}
	}
}
