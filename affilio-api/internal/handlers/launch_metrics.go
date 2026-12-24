package handlers

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"

	"affilio-api/internal/database"

	"github.com/gin-gonic/gin"
)

const launchRefCookie = "or_ref"

// launchRefPattern is the allowlist for a launch ref: lowercase letters,
// digits, and hyphens, at most 32 characters. Callers may send mixed case;
// it is lowercased before the check.
var launchRefPattern = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

// launchRefBuckets are the named refs. test is its own bucket. A value that
// matches the pattern and is not in this set is other. An empty or invalid
// value is direct, which is the visit with no ref.
var launchRefBuckets = map[string]struct{}{
	"padova":   {},
	"amb":      {},
	"hn":       {},
	"x":        {},
	"mcp":      {},
	"direct":   {},
	"test":     {},
	"linkedin": {},
	"blog":     {},
	"reddit":   {},
}

// teamTestUserAgentPrefixes are excluded from the real caller buckets.
// Matching is a case-insensitive prefix of the whole User-Agent.
// HeadlessChrome/ is the Playwright and CI browser string already used in
// these tests. It sits inside a Mozilla prefix, so it is matched as a
// case-insensitive substring of the User-Agent.
var teamTestUserAgentPrefixes = []string{
	"allagio-team-test/",
	"playwright/",
}

// LaunchMetrics is the owner-only read of the daily counters.
// AdminKey is the existing X-Admin-Key. Owner is the existing owner session.
type LaunchMetrics struct {
	DB       *database.DB
	AdminKey string
	Owner    gin.HandlerFunc
}

func LaunchDemo(db *database.DB, limiter *IPRateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if limiter != nil && !limiter.Allow(c.ClientIP()) {
			c.Status(http.StatusTooManyRequests)
			return
		}
		contentType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
		if err != nil || contentType != "application/json" {
			c.Status(http.StatusUnsupportedMediaType)
			return
		}
		var completion struct {
			TutorialID string `json:"tutorial_id"`
			ElapsedMS  *int64 `json:"elapsed_ms"`
		}
		body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
		if err != nil || json.Unmarshal(body, &completion) != nil ||
			strings.TrimSpace(completion.TutorialID) == "" || completion.ElapsedMS == nil || *completion.ElapsedMS < 0 {
			c.Status(http.StatusBadRequest)
			return
		}
		noteLaunchCount(c, db, "demo")
		c.Status(http.StatusNoContent)
	}
}

func (h *LaunchMetrics) Get(c *gin.Context) {
	if !launchAdminOK(c, h.AdminKey) {
		if h.Owner == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		h.Owner(c)
		if c.IsAborted() {
			return
		}
	}
	report, err := h.DB.LaunchReport(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "metrics unavailable"})
		return
	}
	rows := make([]gin.H, 0, len(report.Counts))
	external := map[string]int64{"demo": 0, "proposal": 0, "payment": 0}
	teamTest := map[string]int64{"demo": 0, "proposal": 0, "payment": 0}
	for _, row := range report.Counts {
		rows = append(rows, gin.H{
			"date":        row.Day,
			"event":       row.Event,
			"ref":         row.Ref,
			"caller_type": row.CallerType,
			"count":       row.Count,
		})
		if _, funnelStage := external[row.Event]; funnelStage {
			if row.CallerType == "team_test" || row.Ref == "test" {
				teamTest[row.Event] += row.Count
			} else {
				external[row.Event] += row.Count
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"counts":          rows,
		"waitlist_total":  report.WaitlistTotal,
		"waitlist_by_ref": report.WaitlistByRef,
		"funnel":          gin.H{"external": external, "team_test": teamTest},
	})
}

func launchAdminOK(c *gin.Context, key string) bool {
	if key == "" {
		return false
	}
	provided := c.GetHeader("X-Admin-Key")
	if len(provided) != len(key) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(key)) == 1
}

// bucketLaunchRef maps a raw ref onto a stored bucket.
func bucketLaunchRef(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" || !launchRefPattern.MatchString(raw) {
		return "direct"
	}
	if _, ok := launchRefBuckets[raw]; !ok {
		return "other"
	}
	return raw
}

func launchRefValid(raw string) bool {
	raw = strings.ToLower(strings.TrimSpace(raw))
	return raw != "" && launchRefPattern.MatchString(raw)
}

// launchRef reads the query ref, then the or_ref cookie set on /, /try, and /you.
func launchRef(c *gin.Context) string {
	if raw := strings.TrimSpace(c.Query("ref")); raw != "" {
		return bucketLaunchRef(raw)
	}
	cookie, err := c.Cookie(launchRefCookie)
	if err != nil {
		return "direct"
	}
	return bucketLaunchRef(cookie)
}

// launchCaller classifies the request. The User-Agent itself is not stored.
// team_test is decided first, so a team prefix never lands in browser, cli, or bot.
func launchCaller(c *gin.Context) string {
	teamTest := strings.TrimSpace(c.GetHeader("X-Allagio-Team-Test"))
	if teamTest == "1" || strings.EqualFold(teamTest, "true") {
		return "team_test"
	}
	userAgent := c.Request.UserAgent()
	low := strings.ToLower(strings.TrimSpace(userAgent))
	for _, prefix := range teamTestUserAgentPrefixes {
		if strings.HasPrefix(low, prefix) {
			return "team_test"
		}
	}
	if strings.Contains(low, "headlesschrome/") {
		return "team_test"
	}
	if strings.HasPrefix(low, "allagiocli/") || strings.HasPrefix(low, "allagiomcp/") {
		return "cli"
	}
	if low == "" || isPreviewBot(userAgent) || strings.Contains(low, "bot") {
		return "bot"
	}
	return "browser"
}

// launchEvent is preview for POST /api/preview, and mcp_try when the caller
// is the MCP try surface. The User-Agent prefix AllagioMCP/ or the header
// X-Allagio-Surface: mcp marks that surface.
func launchEvent(c *gin.Context) string {
	if strings.EqualFold(strings.TrimSpace(c.GetHeader("X-Allagio-Surface")), "mcp") {
		return "mcp_try"
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(c.Request.UserAgent())), "allagiomcp/") {
		return "mcp_try"
	}
	return "preview"
}

// rememberLaunchRef stores a valid ref from /, /try, or /you. It does not
// change the response body. An invalid ref leaves any existing cookie alone.
func rememberLaunchRef(c *gin.Context) {
	raw := c.Query("ref")
	if !launchRefValid(raw) {
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     launchRefCookie,
		Value:    bucketLaunchRef(raw),
		Path:     "/",
		MaxAge:   30 * 24 * 3600,
		SameSite: http.SameSiteLaxMode,
		HttpOnly: true,
	})
}

func (h *PreviewHandler) noteLaunch(c *gin.Context) {
	if h != nil {
		noteLaunchCount(c, h.DB, launchEvent(c))
	}
}

func noteLaunchCount(c *gin.Context, db *database.DB, event string) {
	if db == nil {
		return
	}
	_ = db.AddLaunchCount(c.Request.Context(), time.Now().UTC(), event, launchRef(c), launchCaller(c))
}

func noteLaunchProposal(c *gin.Context, db *database.DB, siteID string) {
	noteLaunchWhen(c, db, "proposal", `SELECT NOT demo FROM sites WHERE id=$1`, siteID)
}

func noteLaunchPayment(c *gin.Context, db *database.DB, payoutID string) {
	noteLaunchPaymentFor(c, db, payoutID, launchRef(c), launchCaller(c))
}

func noteLaunchPaymentFor(c *gin.Context, db *database.DB, payoutID, ref, caller string) {
	recordLaunchWhen(c, db, "payment", ref, caller, `SELECT payment_mode='live'
		AND NOT EXISTS (SELECT 1 FROM sites WHERE id=payouts.site_id AND demo)
		FROM payouts WHERE id=$1`, payoutID)
}

func noteLaunchWhen(c *gin.Context, db *database.DB, event, query, id string) {
	recordLaunchWhen(c, db, event, launchRef(c), launchCaller(c), query, id)
}

func recordLaunchWhen(c *gin.Context, db *database.DB, event, ref, caller, query, id string) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
	defer cancel()
	var eligible bool
	if err := db.Pool.QueryRow(ctx, query, id).Scan(&eligible); err == nil && eligible {
		_ = db.AddLaunchCount(ctx, time.Now().UTC(), event, ref, caller)
	}
}

func payoutLaunchSource(c *gin.Context, payload map[string]any) (ref, caller string) {
	ref, _ = payload["launch_ref"].(string)
	caller, _ = payload["launch_caller"].(string)
	if requestRef := launchRef(c); ref == "" || requestRef == "test" {
		ref = requestRef
	}
	if requestCaller := launchCaller(c); caller == "" || requestCaller == "team_test" {
		caller = requestCaller
	}
	return ref, caller
}

// recordOwnerSignup writes a signup row when this sign-in created the owner.
// A later sign-in for the same owner does not add another row.
func (h *HostedHandler) recordOwnerSignup(c *gin.Context, created bool) {
	if !created || h == nil || h.DB == nil {
		return
	}
	_ = h.DB.RecordLaunchSignup(c.Request.Context(), launchRef(c), launchCaller(c), time.Now().UTC())
}
