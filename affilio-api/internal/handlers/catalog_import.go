package handlers

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"io"
	"net/http"
	"strings"

	"affilio-api/internal/database"
	"affilio-api/internal/seedcatalog"

	"github.com/gin-gonic/gin"
)

// CatalogImportMaxBody is the largest catalog document this route reads.
const CatalogImportMaxBody = 2 << 20

// CatalogImportHandler runs seedcatalog.ParseCatalogDocument and seedcatalog.Import.
// Token empty means the route is not offered. Categories and Why are the
// same files seed-catalog reads. A nil map leaves export categories empty.
type CatalogImportHandler struct {
	DB         *database.DB
	Token      string
	Categories map[string]string
	Why        map[string]seedcatalog.WhyNote
}

// MountCatalogImport registers POST /admin/v1/catalog/import when token is set.
// An empty token leaves the route unregistered, so the server answers 404.
func MountCatalogImport(r gin.IRoutes, h CatalogImportHandler) {
	if strings.TrimSpace(h.Token) == "" {
		return
	}
	r.POST("/admin/v1/catalog/import", h.Import)
}

// Import reads {"programs":[...], "expansion":[...]}.
// dry_run defaults to true. A write happens only when dry_run=false.
// An empty or unknown body is 400 and stores nothing.
func (h CatalogImportHandler) Import(c *gin.Context) {
	if strings.TrimSpace(h.Token) == "" {
		c.Status(http.StatusNotFound)
		return
	}
	if !catalogTokenOK(bearerToken(c.GetHeader("Authorization")), h.Token) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	dryRun, ok := catalogDryRun(c.Query("dry_run"))
	if !ok {
		h.writeAudit(c, true, seedcatalog.Report{})
		c.JSON(http.StatusBadRequest, gin.H{"error": "dry_run"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, CatalogImportMaxBody)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		h.writeAudit(c, dryRun, seedcatalog.Report{})
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "body_too_large"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_catalog"})
		return
	}
	req, err := seedcatalog.ParseCatalogDocument(strings.NewReader(string(body)))
	if err != nil {
		h.writeAudit(c, dryRun, seedcatalog.Report{})
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_catalog"})
		return
	}
	req.Categories = h.Categories
	req.Why = h.Why
	report, err := seedcatalog.Import(c.Request.Context(), h.DB, req, !dryRun)
	if err != nil {
		h.writeAudit(c, dryRun, seedcatalog.Report{})
		c.JSON(http.StatusInternalServerError, gin.H{"error": "import_failed"})
		return
	}
	coverage, err := seedcatalog.Coverage(c.Request.Context(), h.DB)
	if err != nil {
		h.writeAudit(c, dryRun, report)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "import_failed"})
		return
	}
	if err := h.writeAudit(c, dryRun, report); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "import_failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"dry_run":     dryRun,
		"created":     report.Create,
		"updated":     report.Update,
		"skipped":     report.Skip,
		"rejected":    report.Rejected(),
		"coverage_ok": coverage.OK(),
		"coverage":    coverage,
	})
}

func (h CatalogImportHandler) writeAudit(c *gin.Context, dryRun bool, report seedcatalog.Report) error {
	_, err := h.DB.Pool.Exec(c.Request.Context(), `
INSERT INTO catalog_import_audits
    (dry_run, created_count, updated_count, skipped_count, rejected_count, caller_ip)
VALUES ($1,$2,$3,$4,$5,$6)`,
		dryRun, report.Create, report.Update, report.Skip, report.Rejected(), c.ClientIP())
	return err
}

func bearerToken(header string) string {
	header = strings.TrimSpace(header)
	const prefix = "bearer "
	if len(header) < len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}

// catalogTokenOK compares SHA-256 digests so a different length does not
// return early. The token is not written to the response or a log line.
func catalogTokenOK(got, want string) bool {
	sumGot := sha256.Sum256([]byte(got))
	sumWant := sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(sumGot[:], sumWant[:]) == 1
}

func catalogDryRun(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "true", "1":
		return true, true
	case "false", "0":
		return false, true
	default:
		return false, false
	}
}
