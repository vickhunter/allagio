package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"affilio-api/internal/chainpay"
	"affilio-api/internal/config"
	"affilio-api/internal/database"
	"affilio-api/internal/entry"
	"affilio-api/internal/handlers"
	"affilio-api/internal/middleware"
	"affilio-api/internal/migrations"
	"affilio-api/internal/orp"
	"affilio-api/internal/preview"
	"affilio-api/internal/seedcatalog"
	"affilio-api/internal/services"
	"affilio-api/internal/version"

	"github.com/gin-gonic/gin"
)

// localSession wires cookie sessions without OIDC so a localhost test can
// approve a device code. It refuses release mode and any non-loopback host.
func localSession(cfg config.Config) bool {
	if os.Getenv("OFFER_RAILS_CI_SESSION") != "1" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(cfg.GinMode), "release") {
		log.Fatal("OFFER_RAILS_CI_SESSION cannot be used when GIN_MODE=release")
	}
	host := strings.TrimSpace(cfg.Host)
	switch host {
	case "", "127.0.0.1", "localhost", "::1":
		return true
	default:
		log.Fatal("OFFER_RAILS_CI_SESSION only listens on localhost")
	}
	return false
}

// loopbackMCPResource is the join-token audience for a process that is bound
// only to loopback and has no PUBLIC_BASE_URL. Empty HOST and 0.0.0.0 listen
// on every interface, so they get no audience. Release mode stays on the
// public URL. The token is minted against the request host, so this string
// has to be that same origin.
func loopbackMCPResource(cfg config.Config) (string, bool) {
	if config.Hosted(cfg.GinMode) {
		return "", false
	}
	host := strings.TrimSpace(cfg.Host)
	switch strings.ToLower(host) {
	case "127.0.0.1", "localhost", "::1":
	default:
		return "", false
	}
	return "http://" + net.JoinHostPort(host, cfg.Port) + "/mcp", true
}

func healthHandler(native bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status":                         "ok",
			"site_installation_registration": true,
			"native_distribution":            native,
			"commit":                         version.Commit(),
		})
	}
}

func readyHandler(db *database.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := db.Pool.Ping(ctx); err != nil {
			c.JSON(503, gin.H{"status": "unavailable", "commit": version.Commit()})
			return
		}
		c.JSON(200, gin.H{"status": "ok", "commit": version.Commit()})
	}
}

// runOutcomes is the `affilio outcomes` worker: one ORP outcome sweep (SPEC
// 14.1), then exit. It never opens a port and never runs migrations — the
// server owns those.
func runOutcomes(cfg config.Config) {
	ctx := context.Background()
	db, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer db.Close()
	host := &handlers.ORPHost{Entry: &handlers.AgentEntry{
		DB: db, BaseURL: cfg.PublicBaseURL,
		Telegram: &services.TelegramClient{Token: cfg.TelegramBotToken, API: cfg.TelegramAPIBase},
	}}
	stats, err := host.SweepOutcomes(ctx, time.Now())
	if err != nil {
		log.Fatalf("outcome sweep: %v", err)
	}
	log.Printf("outcome sweep done: deals=%d sent=%d finals=%d rechecked=%d trades=%d expired=%d paused=%d", stats.Deals, stats.Sent, stats.Finals, stats.Rechecked, stats.Trades, stats.Expired, stats.Paused)
	verified, err := handlers.SweepORPChainPayouts(ctx, db, cfg.PublicBaseURL, chainVerifier(cfg), time.Now())
	if err != nil {
		log.Fatalf("chain payout sweep: %v", err)
	}
	log.Printf("chain payout sweep done: verified=%d", verified)
}

// chainVerifier is the read-only chain reader for dev.allagio.settle-chain.
// A network set to off is not read.
func chainVerifier(cfg config.Config) *chainpay.Verifier {
	rpc := map[string]string{}
	for network, url := range map[string]string{"eip155:8453": cfg.ChainRPCBase, "eip155:84532": cfg.ChainRPCBaseSepolia} {
		if url != "" && url != "off" {
			rpc[network] = url
		}
	}
	return &chainpay.Verifier{RPC: rpc, Confirmations: cfg.ChainConfirmations, Client: &http.Client{Timeout: 10 * time.Second}}
}

func main() {
	cfg := config.Load()
	if len(os.Args) > 1 && os.Args[1] == "outcomes" {
		runOutcomes(cfg)
		return
	}
	if err := cfg.ValidateSecrets(); err != nil {
		log.Fatalf("refusing to start: %v", err)
	}
	if err := cfg.ValidateRuntime(); err != nil {
		log.Fatalf("refusing to start: %v", err)
	}
	if err := cfg.ValidateClaims(); err != nil {
		log.Fatalf("refusing to start: %v", err)
	}
	if err := cfg.ValidateLoadMode(); err != nil {
		log.Fatalf("refusing to start: %v", err)
	}
	ctx := context.Background()

	db, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer db.Close()
	if cfg.AutoMigrate {
		// 038 reads stored faces as UTC. Do not SET the session to UTC here.
		if err := migrations.RequireUTCSession(ctx, db.Pool); err != nil {
			log.Fatalf("%v", err)
		}
		if err := migrations.Apply(ctx, db.Pool); err != nil {
			log.Fatalf("database migration failed: %v", err)
		}
	}

	audit := services.NewAuditLogger(db)
	defer audit.Close()

	r := gin.New()
	r.Use(gin.LoggerWithFormatter(middleware.AccessLogFormatter), gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, _ any) {
		log.Print(middleware.ScrubLoggedIPs("request panic recovered"))
		c.AbortWithStatus(500)
	}))
	if err := middleware.ConfigureTrustedProxies(r, cfg.TrustedProxies); err != nil {
		log.Fatalf("failed to set trusted proxies: %v", err)
	}
	if cfg.PublicBaseURL != "" && cfg.TrustedProxies == "" && cfg.TrustedPlatform == "" {
		log.Print("warning: TRUSTED_PROXIES and TRUSTED_PLATFORM are empty on a hosted service; every request will share the edge IP, collapsing per-IP rate limits into one global bucket")
	}
	r.Use(middleware.CORS(cfg.AllowedOrigins))

	if cfg.POCReportPath != "" {
		if cfg.Host != "127.0.0.1" {
			log.Fatal("POC report requires HOST=127.0.0.1")
		}
		r.GET("/pilot", func(c *gin.Context) { c.File(cfg.POCReportPath) })
	}
	health := healthHandler(cfg.PublicBaseURL != "")
	r.GET("/health", health)
	r.GET("/ready", readyHandler(db))
	var fixtureOrigin *url.URL
	if cfg.LoadMode {
		parsed, err := cfg.FixtureOrigin()
		if err != nil {
			log.Fatalf("refusing to start: %v", err)
		}
		fixtureOrigin = parsed
		log.Printf("load mode: loopback only, preview fixture %s://%s", parsed.Scheme, parsed.Host)
	}
	previewHandler := &handlers.PreviewHandler{
		DB:           db,
		Limiter:      handlers.NewIPRateLimiter(10, time.Minute),
		ImageLimiter: handlers.NewIPRateLimiter(120, time.Minute),
		Fetch:        preview.Fetcher{UseCache: true, FixtureOrigin: fixtureOrigin, FixtureOnly: cfg.LoadMode},
		LoadMode:     cfg.LoadMode,
	}
	r.POST("/api/preview", previewHandler.Preview)
	r.GET("/api/preview/img", previewHandler.Image)
	r.GET("/api/preview/default-offers", previewHandler.DefaultOffers)
	r.POST("/api/funnel/demo", handlers.LaunchDemo(db, handlers.NewIPRateLimiter(60, time.Minute)))
	r.GET("/.well-known/dcp.json", handlers.ServeDCPDiscovery(cfg.PublicBaseURL))
	r.GET("/.well-known/mcp/server-card.json", handlers.ServeMCPServerCard(cfg.PublicBaseURL))
	r.GET("/.well-known/allagio.json", handlers.ServeAllagioDiscovery(cfg.PublicBaseURL))
	r.GET("/.well-known/agent-card.json", handlers.ServeAgentCard(cfg.PublicBaseURL))
	r.GET("/.well-known/agent.json", handlers.ServeAgentCard(cfg.PublicBaseURL))

	v1 := r.Group("/v1")
	v1.Use(middleware.MaxRequestBody(8 << 20))

	sites := &handlers.SitesHandler{
		DB:              db,
		AdminAPIKey:     cfg.AdminAPIKey,
		RegisterLimiter: handlers.NewIPRateLimiter(8, time.Minute),
		Audit:           audit,
		PublicBaseURL:   cfg.PublicBaseURL,
	}
	siteKeys := &handlers.SiteKeysHandler{DB: db, Audit: audit, GracePeriod: cfg.KeyRotationGracePeriod}
	classifier := &services.AIClassifier{
		APIKey:     cfg.ClaudeAPIKey,
		Model:      cfg.ClaudeModel,
		APIURL:     cfg.ClaudeAPIURL,
		APIVersion: cfg.ClaudeAPIVersion,
	}
	scan := &handlers.ScanHandler{DB: db, Classifier: classifier}
	articles := &handlers.ArticlesHandler{DB: db}
	recommendations := &handlers.RecommendationsHandler{DB: db}
	programs := &handlers.ProgramsHandler{DB: db}
	generator := &services.AIContentGenerator{
		APIKey:     cfg.ClaudeAPIKey,
		Model:      cfg.ClaudeModel,
		APIURL:     cfg.ClaudeAPIURL,
		APIVersion: cfg.ClaudeAPIVersion,
	}
	generate := &handlers.GenerateHandler{DB: db, Generator: generator}
	tracking := &handlers.TrackingHandler{DB: db}
	userPrograms := &handlers.UserProgramsHandler{DB: db}
	detect := &handlers.DetectHandler{Classifier: classifier}
	programDiscovery := &handlers.ProgramDiscoveryHandler{DB: db, Audit: audit}
	auditHandler := &handlers.AuditHandler{DB: db}
	makers := &handlers.MakersHandler{
		DB:              db,
		RegisterLimiter: handlers.NewIPRateLimiter(8, time.Minute),
		GracePeriod:     cfg.KeyRotationGracePeriod,
	}
	products := &handlers.ProductsHandler{DB: db}
	offers := &handlers.OffersHandler{DB: db, ClaimsCheck: cfg.ClaimsCheck}
	offerReview := &handlers.OfferReviewHandler{DB: db, ClaimsCheck: cfg.ClaimsCheck, RequireVerifiedConnection: cfg.PublicBaseURL != ""}
	assessments := &handlers.AssessmentsHandler{
		DB: db,
		Engine: &services.ReadinessEngine{
			APIKey:     cfg.ClaudeAPIKey,
			Model:      cfg.ClaudeModel,
			APIURL:     cfg.ClaudeAPIURL,
			APIVersion: cfg.ClaudeAPIVersion,
		},
		Fetch: preview.Fetcher{FixtureOrigin: fixtureOrigin, FixtureOnly: cfg.LoadMode},
	}

	marketplace := &handlers.MarketplaceHandler{DB: db}
	claims := entry.ClaimChecker(entry.StubClaimChecker{})
	if cfg.ClaimsCheck == config.ClaimsReal {
		claims = entry.PageClaimChecker{}
	}
	placements := &handlers.PlacementsHandler{DB: db, RequireVerifiedConnection: cfg.PublicBaseURL != "", Claims: claims}
	payouts := &handlers.PayoutsHandler{DB: db}
	redirects := &handlers.RedirectsHandler{
		DB:           db,
		RateLimiter:  handlers.NewIPRateLimiter(120, time.Minute),
		HomeURL:      handlers.OfferRailsHome,
		IPSaltSecret: cfg.APIKeySecret,
	}
	var connectionCipher *services.ConnectionCipher
	if cfg.ConnectionEncryptionKey != "" {
		connectionCipher, err = services.NewConnectionCipher(cfg.ConnectionEncryptionKey)
		if err != nil {
			log.Fatal(err)
		}
	}
	connections := &handlers.PaymentConnectionsHandler{DB: db, Cipher: connectionCipher}
	var oauthResources []string
	var hosted *handlers.HostedHandler
	if cfg.PublicBaseURL != "" {
		if err = handlers.ValidatePublicURL(cfg.PublicBaseURL); err != nil {
			log.Fatal(err)
		}
		cfg.PublicBaseURL = strings.TrimRight(cfg.PublicBaseURL, "/")
		placements.BaseURL = cfg.PublicBaseURL
		redirects.HomeURL = cfg.PublicBaseURL + "/"
		assessments.Engine.PublicBaseURL = cfg.PublicBaseURL
		assessments.BaseURL = cfg.PublicBaseURL
		hosted = &handlers.HostedHandler{DB: db, BaseURL: cfg.PublicBaseURL, LoopbackURL: "http://127.0.0.1:" + cfg.Port, Limiter: handlers.NewIPRateLimiter(240, time.Minute), Payments: &handlers.MerchantConnectionsHandler{DB: db, Cipher: connectionCipher, Verifier: &services.StripeAPI{}, BaseURL: cfg.PublicBaseURL}, AssetsPath: cfg.UIAssetsPath, DownloadsPath: cfg.DownloadsPath, OperatorID: cfg.OperatorOwnerID, Assessments: assessments, ClaimsCheck: cfg.ClaimsCheck, TrustedProxies: cfg.TrustedProxies, Render: cfg.Render, TrustedPlatform: cfg.TrustedPlatform, Chain: chainVerifier(cfg), Mail: &services.Mailer{Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser, Password: cfg.SMTPPassword, From: cfg.SignInFrom}}
		if err = hosted.LoadWorkspace(); err != nil {
			log.Fatalf("workspace assets failed: %v", err)
		}
		hosted.Mount(r)
		oauthResources = append(oauthResources, cfg.PublicBaseURL+"/mcp")
	} else if resource, ok := loopbackMCPResource(cfg); ok {
		oauthResources = append(oauthResources, resource)
	}
	launchMetrics := &handlers.LaunchMetrics{DB: db, AdminKey: cfg.AdminAPIKey}
	if hosted != nil {
		launchMetrics.Owner = hosted.RequireOwnerSession
	}
	v1.GET("/launch-metrics", launchMetrics.Get)
	webhooks := &handlers.WebhooksHandler{
		Cipher: connectionCipher,
		DB:     db,
		Secrets: map[string]string{
			"stripe":       cfg.StripeWebhookSecret,
			"lemonsqueezy": cfg.LemonSqueezyWebhookSecret,
			"polar":        cfg.PolarWebhookSecret,
		},
	}

	previewLimiter := handlers.NewIPRateLimiter(30, time.Minute)
	v1.POST("/revenue/preview", func(c *gin.Context) {
		if handlers.LimitPreviewRevenue(c, previewLimiter) {
			return
		}
		placements.Find(c)
	})
	v1.POST("/sites/register", sites.Register)
	v1.GET("/health", health)
	v1.DELETE("/sites", sites.Delete)
	v1.POST("/makers/register", makers.Register)
	v1.GET("/go/:code", redirects.Go)
	v1.HEAD("/go/:code", redirects.Go)
	v1.GET("/m/:code", redirects.Monetization)
	v1.HEAD("/m/:code", redirects.Monetization)
	v1.POST("/webhooks/:provider", webhooks.Receive)
	v1.POST("/webhooks/:provider/:product_id", webhooks.Receive)
	workerCtx, cancelWorker := context.WithCancel(ctx)
	defer cancelWorker()
	if hosted != nil && cfg.OIDCIssuer != "" {
		issuer, clientID, clientSecret, callback := cfg.OIDCIssuer, cfg.OIDCClientID, cfg.OIDCClientSecret, cfg.PublicBaseURL+"/auth/callback"
		go handlers.DiscoverOwnerLogin(workerCtx, hosted, clientSecret, func() (services.OwnerLogin, error) {
			return services.NewOIDCLogin(workerCtx, issuer, clientID, clientSecret, callback)
		})
	}
	go webhooks.RunWorker(workerCtx)
	go handlers.PurgeClickSignals(workerCtx, db)
	mailer := &services.Mailer{Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser, Password: cfg.SMTPPassword, From: cfg.DigestFrom}
	if mailer.Enabled() {
		go (&handlers.DigestEmailRunner{DB: db, Mailer: mailer, BaseURL: cfg.PublicBaseURL}).RunWorker(workerCtx)
	}
	tg := &services.TelegramClient{Token: cfg.TelegramBotToken, API: cfg.TelegramAPIBase}
	if tg.Enabled() {
		if err := tg.GetMe(ctx); err != nil {
			log.Printf("telegram: getMe failed: %v", err)
		}
		go (&handlers.TelegramRunner{DB: db, TG: tg, BaseURL: cfg.PublicBaseURL}).RunWorker(workerCtx)
		assessments.Telegram = tg
		if hosted != nil {
			hosted.Telegram = tg
		}
	}
	mcp := &handlers.MCPHandler{
		LoopbackURL: "http://127.0.0.1:" + cfg.Port,
		RateLimiter: handlers.NewIPRateLimiter(240, time.Minute),
	}
	v1.POST("/mcp", mcp.Receive)
	v1.Match([]string{http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodOptions}, "/mcp", mcp.MethodNotAllowed)

	openSignup := handlers.NewIPRateLimiter(handlers.OpenSignupPerMinute, time.Minute)
	addressKey, addressWarning := services.ClientAddressHMACKey(cfg.APIKeySecret)
	if addressWarning != "" {
		log.Print(addressWarning)
	}
	agentEntry := &handlers.AgentEntry{
		DB:                 db,
		BaseURL:            strings.TrimRight(cfg.PublicBaseURL, "/"),
		Claims:             claims,
		AccountLimiter:     openSignup,
		TokenLimiter:       openSignup,
		AddressKey:         addressKey,
		ListenHost:         cfg.Host,
		Render:             cfg.Render,
		TrustedPlatform:    cfg.TrustedPlatform,
		LoadMode:           cfg.LoadMode,
		DeviceLimiter:      handlers.NewIPRateLimiter(30, time.Minute),
		PluginOfflineAfter: cfg.PluginOfflineAfter,
		StatusLimiter:      handlers.NewPlacementPollLimiter(),
		ClaimsCheck:        cfg.ClaimsCheck,
		AssetsPath:         cfg.UIAssetsPath,
		Telegram:           tg,
	}
	if hosted != nil {
		agentEntry.Owner = hosted.RequireOwnerSession
	} else if localSession(cfg) {
		if cfg.Host == "" {
			cfg.Host = "127.0.0.1"
		}
		base := "http://" + net.JoinHostPort(cfg.Host, cfg.Port)
		agentEntry.BaseURL = base
		agentEntry.Owner = (&handlers.HostedHandler{DB: db, BaseURL: base}).RequireOwnerSession
		log.Printf("local session auth enabled for %s", base)
	}
	agentEntry.Mount(r)
	// The host signing key derives deterministically from API_KEY_SECRET: no
	// new env to manage, stable across restarts, secret never leaves the box.
	hostSeed := sha256.Sum256([]byte("orp-host-signing:" + cfg.APIKeySecret))
	hostSigner := &orp.Signer{Kid: "host", Key: ed25519.NewKeyFromSeed(hostSeed[:])}
	deals := &handlers.ORPHost{
		Entry:           agentEntry,
		SuggestLimiter:  handlers.NewIPRateLimiter(30, time.Minute),
		SlotLimiter:     handlers.NewIPRateLimiter(120, time.Minute),
		MessageLimiter:  handlers.NewIPRateLimiter(30, time.Minute),
		ValidateLimiter: handlers.NewIPRateLimiter(30, time.Minute),
		Signer:          hostSigner,
		Chain:           chainVerifier(cfg),
	}
	deals.Mount(r)
	if hosted != nil {
		hosted.Deals = deals
	}
	(&handlers.A2A{Entry: agentEntry, Engine: r}).Mount(r)
	signals := v1.Group("/agent-signals")
	signals.Use(middleware.AdminKeyAuth(cfg.AdminAPIKey, audit))
	signals.GET("", agentEntry.AgentSignals)

	secured := v1.Group("/")
	secured.Use(middleware.APIKeyAuth(db, audit, oauthResources...))
	secured.GET("/sites/current", sites.Current)
	secured.GET("/sites/:id", sites.Get)
	secured.POST("/sites/:id/verify", sites.Verify)
	if hosted != nil {
		secured.GET("/sites/owner-connection", hosted.SiteConnectionStatus)
		secured.POST("/sites/owner-connection", hosted.StartSiteConnection)
	}
	{
		secured.POST("/scan/full", scan.ScanFull)
		secured.POST("/scan/single", scan.ScanSingle)
		secured.GET("/scan/status", scan.ScanStatus)

		secured.GET("/articles", articles.List)
		secured.GET("/articles/:id", articles.Get)

		secured.GET("/recommendations", recommendations.List)
		secured.GET("/recommendations/:id", recommendations.Get)
		secured.PATCH("/recommendations/:id", recommendations.Patch)

		secured.POST("/generate/content", generate.GenerateContent)
		secured.POST("/insert/confirm", generate.ConfirmInsert)

		secured.GET("/programs", programs.List)
		secured.GET("/programs/search", programs.Search)

		secured.POST("/detect/links", detect.DetectLinks)
		secured.POST("/user-programs/import", userPrograms.Import)
		secured.GET("/user-programs", userPrograms.List)
		secured.POST("/user-programs", userPrograms.Create)
		secured.DELETE("/user-programs/:id", userPrograms.Delete)

		secured.POST("/track/click", tracking.TrackClick)
		secured.GET("/track/articles", tracking.ArticleClickCounts)
		secured.GET("/track/recommendations", tracking.RecommendationClickCounts)
		secured.GET("/track/summary", tracking.Summary)
		secured.GET("/track/trends", tracking.Trends)
		secured.GET("/track/attribution", tracking.Attribution)
		secured.GET("/track/funnel", tracking.Funnel)
		secured.GET("/track/export", tracking.Export)
		secured.GET("/track/cohorts", tracking.Cohorts)
		secured.GET("/track/recommendation-quality", tracking.RecommendationQuality)
		secured.GET("/track/retention", tracking.Retention)
		secured.GET("/track/recommendation-tuning", tracking.RecommendationTuning)

		secured.POST("/revenue/opportunities", placements.Find)
		secured.POST("/placements", placements.Prepare)
		secured.GET("/placements", placements.List)
		secured.POST("/placements/:id/commit", placements.Commit)
		secured.POST("/placements/:id/receipt", placements.RecordReceipt)
		secured.POST("/placements/:id/refuse", placements.Refuse)
		secured.POST("/placements/:id/removed", placements.MarkRemoved)
		// Revoke lives on AgentEntry so a site owner or the offer's maker can call it.
		secured.GET("/marketplace/offers", marketplace.ListOffers)
		secured.POST("/marketplace/offers/:id/join", marketplace.JoinOffer)

		secured.GET("/payouts/balance", payouts.Balance)
		secured.GET("/payouts/history", payouts.History)
		secured.POST("/payouts/:id/confirm-received", payouts.ConfirmReceived)
	}

	maker := v1.Group("/maker")
	maker.Use(middleware.MakerKeyAuth(db, oauthResources...))
	maker.Use(middleware.LimitOfferScope())
	{
		maker.GET("/getting-started", products.GettingStarted)
		maker.POST("/products", products.Create)
		maker.GET("/products", products.List)
		maker.GET("/products/:id", products.Get)
		maker.PATCH("/products/:id", products.Patch)
		maker.POST("/products/:id/assess", assessments.Assess)
		maker.GET("/products/:id/assessments", assessments.List)

		maker.POST("/offers", offers.Create)
		maker.GET("/offers", offers.List)
		maker.GET("/offers/:id", offers.Get)
		maker.PATCH("/offers/:id", offers.Patch)
		maker.POST("/offers/:id/submit", offers.Submit)
		maker.GET("/offers/:id/matches", offers.Matches)

		maker.GET("/earnings", payouts.MakerEarnings)
		reports := &handlers.RefundReportHandler{DB: db}
		maker.POST("/sales", reports.ReportSale)
		maker.POST("/refunds", reports.ReportRefund)
	}
	listings := v1.Group("/listings")
	listings.Use(middleware.MakerKeyAuth(db, oauthResources...))
	listings.Use(middleware.LimitOfferScope())
	listings.GET("", offers.Listings)

	admin := v1.Group("/program-discovery")
	admin.Use(middleware.AdminKeyAuth(cfg.AdminAPIKey, audit))
	{
		admin.GET("/queue", programDiscovery.List)
		admin.POST("/queue/:id/review", programDiscovery.Review)
		admin.POST("/queue/:id/promote", programDiscovery.Promote)
		admin.POST("/sites/rotate-key", siteKeys.Rotate)
		admin.GET("/audit/events", auditHandler.List)
		admin.GET("/audit/alerts", auditHandler.Alerts)
	}

	offerAdmin := v1.Group("/offer-review")
	offerAdmin.Use(middleware.AdminKeyAuth(cfg.AdminAPIKey, audit))
	{
		offerAdmin.GET("/queue", offerReview.Queue)
		offerAdmin.POST("/placements/:id/approve", placements.Approve)
		offerAdmin.POST("/steps/:id/approve", offerReview.ApproveStep)
		offerAdmin.POST("/agent-access/sites/:site_id", placements.CreateAgentAccess)
		offerAdmin.POST("/agent-access/:id/revoke", placements.RevokeAgentAccess)
		offerAdmin.POST("/products/:id/connection", connections.Create)
		offerAdmin.POST("/:id/approve", offerReview.Approve)
		offerAdmin.POST("/:id/reject", offerReview.Reject)
		offerAdmin.POST("/makers/rotate-key", makers.RotateKey)
		offerAdmin.POST("/makers/:id/trust", offerReview.SetMakerTrust)
		offerAdmin.GET("/flagged-conversions", offerReview.FlaggedConversions)
		offerAdmin.POST("/conversions/:id/clear-flag", offerReview.ClearConversionFlag)
	}

	checkAdmin := v1.Group("/check-reviews")
	checkAdmin.Use(middleware.AdminKeyAuth(cfg.AdminAPIKey, audit))
	{
		checkAdmin.GET("/queue", deals.CheckReviews)
		checkAdmin.POST("/:id/answer", deals.AnswerCheckReview)
	}

	if hosted != nil {
		pageAdmin := v1.Group("/deal-pages")
		pageAdmin.Use(middleware.AdminKeyAuth(cfg.AdminAPIKey, audit))
		pageAdmin.GET("/queue", hosted.DealPagesToConfirm)
		pageAdmin.POST("/:id/answer", hosted.AnswerDealPage)
	}

	payoutAdmin := v1.Group("/payout-batches")
	payoutAdmin.Use(middleware.AdminKeyAuth(cfg.AdminAPIKey, audit))
	{
		payoutAdmin.POST("/run", payouts.RunBatch)
		payoutAdmin.POST("/:id/mark-paid", payouts.MarkPaid)
	}

	if strings.TrimSpace(cfg.CatalogAdminToken) != "" {
		catalogAdmin := r.Group("/admin/v1/catalog")
		categories, why := catalogSideData()
		catalogImport := handlers.CatalogImportHandler{
			DB:         db,
			Token:      cfg.CatalogAdminToken,
			Categories: categories,
			Why:        why,
		}
		catalogAdmin.POST("/import", catalogImport.Import)
	}

	if hosted == nil {
		handlers.InstallSlashRedirect(r)
	}
	addr := net.JoinHostPort(cfg.Host, cfg.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	log.Printf("Affilio API listening on %s", addr)
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Print("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("forced shutdown: %v", err)
	}
	cancelWorker()
}

// catalogSideData loads the same category map and export why files seed-catalog
// reads. CATALOG_DIR is that directory. Empty means walk up from the working
// directory. A missing file leaves export rows without a taxonomy slug.
// Expansion rows carry their own slug. The admin token is not read here.
func catalogSideData() (map[string]string, map[string]seedcatalog.WhyNote) {
	dir := os.Getenv("CATALOG_DIR")
	var categories map[string]string
	if path := seedcatalog.FindCatalogFile("category-map.json", dir); path != "" {
		loaded, err := seedcatalog.LoadCategoryMap(path)
		if err != nil {
			log.Printf("catalog import: category map was not loaded")
		} else {
			categories = loaded
		}
	}
	var why map[string]seedcatalog.WhyNote
	if path := seedcatalog.FindCatalogFile("export-why.json", dir); path != "" {
		loaded, err := seedcatalog.LoadExportWhy(path)
		if err != nil {
			log.Printf("catalog import: export why was not loaded")
		} else {
			why = loaded
		}
	}
	return categories, why
}
