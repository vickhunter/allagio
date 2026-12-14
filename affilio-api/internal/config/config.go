package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

type Config struct {
	Port             string
	Host             string
	POCReportPath    string
	PublicBaseURL    string
	DocsUseBaseURL   bool
	UIAssetsPath     string
	DownloadsPath    string
	OperatorOwnerID  string
	AutoMigrate      bool
	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret string
	DatabaseURL      string
	ClaudeAPIKey     string
	ClaudeModel      string
	ClaudeAPIURL     string
	ClaudeAPIVersion string
	AllowedOrigins   string
	TrustedProxies   string
	// Render is true when RENDER=true, which Render sets on its services.
	Render bool
	// Railway is detected by the presence of a Railway service variable.
	Railway bool
	// TrustedPlatform is a dedicated client-IP header, used as Gin's
	// TrustedPlatform when the host sets one. Empty leaves that path off.
	TrustedPlatform string
	GinMode         string
	APIKeySecret    string
	AdminAPIKey     string
	// CatalogAdminToken is ALLAGIO_ADMIN_TOKEN. Empty means the catalog
	// import route is not mounted. It is not the admin API key.
	CatalogAdminToken      string
	KeyRotationGracePeriod time.Duration
	PluginOfflineAfter     time.Duration

	ConnectionEncryptionKey   string
	StripeWebhookSecret       string
	LemonSqueezyWebhookSecret string
	PolarWebhookSecret        string

	// Outbound email for the owner weekly digest. Disabled unless
	// SMTPHost and DigestFrom are set; SMTPPort defaults to 587
	// (STARTTLS); 465 uses implicit TLS.
	SMTPHost     string
	SMTPPort     string
	SMTPUser     string
	SMTPPassword string
	DigestFrom   string

	// Chain rail RPC for dev.allagio.settle-chain. Read-only JSON-RPC URLs
	// for Base and Base Sepolia; "off" disables a network.
	ChainRPCBase        string
	ChainRPCBaseSepolia string
	// ChainConfirmations is the block depth a chain payout needs.
	ChainConfirmations int64

	// Outbound Telegram channel for owners: a long-polling bot plus direct
	// messages for the same events the owner webhook gets. Disabled unless
	// TelegramBotToken is set; TelegramAPIBase exists for tests.
	TelegramBotToken string
	TelegramAPIBase  string

	// ClaimsCheck is the resolved CLAIMS_CHECK mode: stub, real, or off-local.
	ClaimsCheck    string
	claimsCheckErr error
	// PendingDiscovery is true only when waiting offers and spaces may be
	// found. ALLAGIO_TEST_DISCOVERY=1 opts in, and so does CLAIMS_CHECK set
	// to stub or off-local. An unset CLAIMS_CHECK stays off, including when
	// the resolved mode is the hosted stub default.
	PendingDiscovery          bool
	AllowLoopbackVerification bool

	// LoadMode counts X-Forwarded-For from a loopback peer and lets preview
	// fetch one loopback fixture. ValidateLoadMode refuses every other host
	// and a release build. The per-address caps stay at their production values.
	LoadMode          bool
	LoadFixtureOrigin string
}

const (
	// ClaimsStub holds every untrusted offer in review. It is the hosted default.
	ClaimsStub = "stub"
	// ClaimsReal runs the page checker. A hosted server accepts it when
	// CLAIMS_CHECK is set to real. An empty value on a hosted server stays stub.
	ClaimsReal = "real"
	// ClaimsOffLocal keeps today's four listing checks. Local and dev only.
	ClaimsOffLocal = "off-local"
)

func Load() Config {
	graceHours, _ := strconv.Atoi(getEnvValue("KEY_ROTATION_GRACE_HOURS", "24"))
	if graceHours <= 0 {
		graceHours = 24
	}
	offlineAfter := 10 * time.Minute
	if raw := strings.TrimSpace(os.Getenv("PLUGIN_OFFLINE_AFTER")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			offlineAfter = parsed
		}
	}
	rawClaims := os.Getenv("CLAIMS_CHECK")
	testDiscovery := os.Getenv("ALLAGIO_TEST_DISCOVERY")
	claims, claimsErr := ResolveClaimsCheck(os.Getenv("GIN_MODE"), rawClaims)
	return Config{
		Port:                   getEnvValue("PORT", "8080"),
		Host:                   os.Getenv("HOST"),
		POCReportPath:          os.Getenv("POC_REPORT_PATH"),
		PublicBaseURL:          os.Getenv("PUBLIC_BASE_URL"),
		DocsUseBaseURL:         strings.TrimSpace(os.Getenv(DocsUseBaseURLEnv)) == "1",
		ChainRPCBase:           envDefault("ORP_CHAIN_RPC_BASE", "https://mainnet.base.org"),
		ChainRPCBaseSepolia:    envDefault("ORP_CHAIN_RPC_BASE_SEPOLIA", "https://sepolia.base.org"),
		ChainConfirmations:     chainConfirmations(os.Getenv("ORP_CHAIN_CONFIRMATIONS")),
		UIAssetsPath:           os.Getenv("UI_ASSETS_PATH"),
		DownloadsPath:          os.Getenv("DOWNLOADS_PATH"),
		OperatorOwnerID:        os.Getenv("OPERATOR_OWNER_ID"),
		AutoMigrate:            os.Getenv("AUTO_MIGRATE") == "true",
		OIDCIssuer:             os.Getenv("OIDC_ISSUER"),
		OIDCClientID:           os.Getenv("OIDC_CLIENT_ID"),
		OIDCClientSecret:       os.Getenv("OIDC_CLIENT_SECRET"),
		DatabaseURL:            getEnvValue("DATABASE_URL", "postgresql://affilio:password@localhost:5432/affilio"),
		ClaudeAPIKey:           os.Getenv("CLAUDE_API_KEY"),
		ClaudeModel:            getEnvValue("CLAUDE_MODEL", "claude-sonnet-4-5-20250929"),
		ClaudeAPIURL:           getEnvValue("CLAUDE_API_URL", ""),
		ClaudeAPIVersion:       getEnvValue("CLAUDE_API_VERSION", ""),
		AllowedOrigins:         getEnvValue("ALLOWED_ORIGINS", "*"),
		TrustedProxies:         os.Getenv("TRUSTED_PROXIES"),
		Render:                 strings.EqualFold(strings.TrimSpace(os.Getenv("RENDER")), "true"),
		Railway:                os.Getenv("RAILWAY_ENVIRONMENT") != "" || os.Getenv("RAILWAY_PROJECT_ID") != "",
		TrustedPlatform:        strings.TrimSpace(os.Getenv("TRUSTED_PLATFORM")),
		GinMode:                os.Getenv("GIN_MODE"),
		APIKeySecret:           os.Getenv("API_KEY_SECRET"),
		AdminAPIKey:            getEnvValue("ADMIN_API_KEY", ""),
		CatalogAdminToken:      os.Getenv("ALLAGIO_ADMIN_TOKEN"),
		KeyRotationGracePeriod: time.Duration(graceHours) * time.Hour,
		PluginOfflineAfter:     offlineAfter,

		ConnectionEncryptionKey:   os.Getenv("CONNECTION_ENCRYPTION_KEY"),
		StripeWebhookSecret:       os.Getenv("STRIPE_WEBHOOK_SECRET"),
		LemonSqueezyWebhookSecret: os.Getenv("LEMONSQUEEZY_WEBHOOK_SECRET"),
		PolarWebhookSecret:        os.Getenv("POLAR_WEBHOOK_SECRET"),
		SMTPHost:                  os.Getenv("SMTP_HOST"),
		SMTPPort:                  os.Getenv("SMTP_PORT"),
		SMTPUser:                  os.Getenv("SMTP_USER"),
		SMTPPassword:              os.Getenv("SMTP_PASSWORD"),
		DigestFrom:                getEnvValue("DIGEST_FROM", "Allagio <digest@allagio.dev>"),
		TelegramBotToken:          os.Getenv("TELEGRAM_BOT_TOKEN"),
		TelegramAPIBase:           os.Getenv("TELEGRAM_API_BASE"),
		ClaimsCheck:               claims,
		claimsCheckErr:            claimsErr,
		PendingDiscovery:          PendingDiscoveryEnabled(rawClaims, testDiscovery),
		AllowLoopbackVerification: explicitTestDiscovery(testDiscovery),
		LoadMode:                  envLoadMode(os.Getenv("ALLAGIO_LOAD_MODE")),
		LoadFixtureOrigin:         strings.TrimSpace(os.Getenv("ALLAGIO_LOAD_FIXTURE_ORIGIN")),
	}
}

// Hosted reports whether this process is the hosted server. The signal is
// GIN_MODE=release, the same check ValidateRuntime uses. Empty, debug, and
// test are local or dev.
func Hosted(ginMode string) bool {
	return strings.EqualFold(strings.TrimSpace(ginMode), "release")
}

// PendingDiscoveryEnabled reports whether waiting offers and spaces are
// discoverable. The flag ALLAGIO_TEST_DISCOVERY opts in when it is 1, true,
// yes, or on. CLAIMS_CHECK set to stub or off-local also opts in. An empty
// CLAIMS_CHECK does not, even though a hosted server resolves that empty
// value to stub.
func PendingDiscoveryEnabled(rawClaims, testDiscovery string) bool {
	if explicitTestDiscovery(testDiscovery) {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(rawClaims)) {
	case ClaimsStub, ClaimsOffLocal:
		return true
	default:
		return false
	}
}

func explicitTestDiscovery(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// ResolveClaimsCheck applies CLAIMS_CHECK. An empty value is stub on a hosted
// server and off-local everywhere else. off-local is refused when
// GIN_MODE=release. real is allowed on a hosted server and compares the
// listing card with the merchant page. The hosted default stays stub.
func ResolveClaimsCheck(ginMode, raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	hosted := Hosted(ginMode)
	switch mode {
	case "":
		if hosted {
			return ClaimsStub, nil
		}
		return ClaimsOffLocal, nil
	case ClaimsStub:
		return ClaimsStub, nil
	case ClaimsOffLocal:
		if hosted {
			return "", errors.New("CLAIMS_CHECK=off-local is only for local and dev. A hosted server (GIN_MODE=release) stays on stub")
		}
		return ClaimsOffLocal, nil
	case ClaimsReal:
		return ClaimsReal, nil
	default:
		return "", errors.New("CLAIMS_CHECK must be stub, real, or off-local")
	}
}

// ValidateClaims refuses to boot when CLAIMS_CHECK is unknown or when a hosted
// server asks for off-local.
func (c Config) ValidateClaims() error {
	return c.claimsCheckErr
}

// SecretRefused reports an API key secret the server must not boot with.
func SecretRefused(secret string) error {
	secret = strings.TrimSpace(secret)
	if secret == "" || secret == "dev-secret" {
		return errors.New("API_KEY_SECRET must be set to a non-default value")
	}
	return nil
}

// ValidateSecrets refuses to boot outside tests when the API key secret is
// missing or still the development value.
func (c Config) ValidateSecrets() error {
	if testing.Testing() {
		return nil
	}
	return SecretRefused(c.APIKeySecret)
}

// ValidateRuntime refuses to boot a release process that still has the
// development API key secret or a wildcard CORS allowlist.
func (c Config) ValidateRuntime() error {
	if !Hosted(c.GinMode) {
		return nil
	}
	secret := strings.TrimSpace(c.APIKeySecret)
	if secret == "" || secret == "dev-secret" {
		return errors.New("API_KEY_SECRET must be set to a non-default value when GIN_MODE=release")
	}
	origins := strings.TrimSpace(c.AllowedOrigins)
	if origins == "" || origins == "*" {
		return errors.New("ALLOWED_ORIGINS must list explicit origins when GIN_MODE=release")
	}
	return nil
}

func getEnvValue(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}

func envDefault(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

// chainConfirmations reads ORP_CHAIN_CONFIRMATIONS. Empty or invalid is 10.
func chainConfirmations(raw string) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || n < 1 {
		return 10
	}
	return n
}
