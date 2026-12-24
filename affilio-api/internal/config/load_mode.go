package config

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

func envLoadMode(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// ValidateLoadMode refuses to start when load mode is combined with a
// public host, a release build, a public base URL, or a database that is
// not on loopback. The caps are unchanged. The mode only lets a loopback
// process treat each request's documentation address as the client.
func (c Config) ValidateLoadMode() error {
	origin := strings.TrimSpace(c.LoadFixtureOrigin)
	if !c.LoadMode && origin == "" {
		return nil
	}
	if !c.LoadMode {
		return errors.New("ALLAGIO_LOAD_MODE refuses to start: ALLAGIO_LOAD_FIXTURE_ORIGIN is set while load mode is off")
	}
	if Hosted(c.GinMode) {
		return errors.New("ALLAGIO_LOAD_MODE refuses to start when GIN_MODE=release")
	}
	if c.Render {
		return errors.New("ALLAGIO_LOAD_MODE refuses to start when RENDER=true")
	}
	if strings.TrimSpace(c.TrustedPlatform) != "" {
		return errors.New("ALLAGIO_LOAD_MODE refuses to start when TRUSTED_PLATFORM is set")
	}
	if !loopbackBind(c.Host) {
		return errors.New("ALLAGIO_LOAD_MODE refuses to start unless HOST is 127.0.0.1, ::1, or localhost")
	}
	if err := requireLoopbackBase(c.PublicBaseURL); err != nil {
		return err
	}
	if err := requireLoopbackDatabase(c.DatabaseURL); err != nil {
		return err
	}
	if _, err := c.FixtureOrigin(); err != nil {
		return err
	}
	return nil
}

// FixtureOrigin is the one preview origin load mode may fetch.
func (c Config) FixtureOrigin() (*url.URL, error) {
	return parseFixtureOrigin(c.LoadFixtureOrigin)
}

func loopbackBind(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "127.0.0.1", "localhost", "::1":
		return true
	default:
		return false
	}
}

func loopbackHost(host string) bool {
	host = strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func requireLoopbackBase(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" || !loopbackHost(parsed.Hostname()) {
		return errors.New("ALLAGIO_LOAD_MODE refuses to start unless PUBLIC_BASE_URL is empty or loopback")
	}
	return nil
}

func requireLoopbackDatabase(raw string) error {
	host := databaseHost(raw)
	if host == "" || !loopbackHost(host) {
		return errors.New("ALLAGIO_LOAD_MODE refuses to start unless DATABASE_URL points at loopback")
	}
	return nil
}

func databaseHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if parsed, err := url.Parse(raw); err == nil && parsed.Hostname() != "" && (parsed.Scheme == "postgres" || parsed.Scheme == "postgresql") {
		return parsed.Hostname()
	}
	for _, field := range strings.Fields(raw) {
		key, value, ok := strings.Cut(field, "=")
		if ok && strings.EqualFold(key, "host") {
			return value
		}
	}
	return ""
}

func parseFixtureOrigin(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Scheme != "http" || parsed.Port() == "" {
		return nil, errors.New("ALLAGIO_LOAD_MODE refuses to start unless ALLAGIO_LOAD_FIXTURE_ORIGIN is http://127.0.0.1:<port> or http://[::1]:<port>")
	}
	if parsed.EscapedPath() != "" && parsed.EscapedPath() != "/" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("ALLAGIO_LOAD_MODE refuses to start unless ALLAGIO_LOAD_FIXTURE_ORIGIN is an origin with no path")
	}
	name := parsed.Hostname()
	ip := net.ParseIP(name)
	if ip == nil || !ip.IsLoopback() {
		return nil, errors.New("ALLAGIO_LOAD_MODE refuses to start unless ALLAGIO_LOAD_FIXTURE_ORIGIN is http://127.0.0.1:<port> or http://[::1]:<port>")
	}
	return parsed, nil
}
