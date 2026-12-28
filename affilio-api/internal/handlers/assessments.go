package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/preview"
	"affilio-api/internal/services"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

type AssessmentsHandler struct {
	DB     *database.DB
	Engine *services.ReadinessEngine
	Fetch  preview.Fetcher
	// Telegram pushes assessment.finished to a linked chat; BaseURL builds
	// the workspace link in that message.
	Telegram *services.TelegramClient
	BaseURL  string
}

type assessRequest struct {
	RefParam    string              `json:"ref_param"`
	CheckoutURL string              `json:"checkout_url"`
	ShopFacts   *services.ShopFacts `json:"shop_facts"`
}

// Assess runs the readiness check catalog against the product's live pages,
// stores the assessment, and updates the product's readiness gate. Offers can
// only be submitted for listing while the product is 'ready'.
func (h *AssessmentsHandler) Assess(c *gin.Context) {
	product, err := h.DB.GetProduct(c.Request.Context(), makerID(c), c.Param("id"))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load product"})
		return
	}
	var req assessRequest
	_ = c.ShouldBindJSON(&req)
	if req.ShopFacts != nil && c.GetString("grant_id") == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "shop_facts needs an app connected with OAuth"})
		return
	}

	result := h.Engine.Assess(c.Request.Context(), services.ReadinessProduct{
		Name:            product.Name,
		Tagline:         product.Tagline,
		WebsiteURL:      product.WebsiteURL,
		DocsURL:         product.DocsURL,
		PricingURL:      product.PricingURL,
		PaymentProvider: product.PaymentProvider,
		RefParam:        strings.TrimSpace(req.RefParam),
		CheckoutURL:     strings.TrimSpace(req.CheckoutURL),
		ShopFacts:       req.ShopFacts,
	})

	checksJSON, err := json.Marshal(result.Checks)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to encode assessment"})
		return
	}
	assessmentID, err := h.DB.InsertReadinessAssessment(c.Request.Context(), product.ID, result.Score, checksJSON, result.AISummary)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to store assessment"})
		return
	}
	if err := h.DB.UpdateProductReadiness(c.Request.Context(), product.ID, result.Score, result.Status); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update product readiness"})
		return
	}
	if result.Category != "" || len(result.Keywords) > 0 || len(result.Tags) > 0 {
		_ = h.DB.FillProductTaxonomy(c.Request.Context(), product.ID, result.Category, result.Keywords, result.Tags)
	}
	verified, err := h.verifyProduct(c.Request.Context(), product)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify product domain"})
		return
	}
	h.notifyOwner(c, product, result)
	c.JSON(http.StatusOK, gin.H{
		"assessment_id":    assessmentID,
		"product_id":       product.ID,
		"readiness_status": result.Status,
		"readiness_score":  result.Score,
		"checks":           result.Checks,
		"fix_hints":        fixHints(result.Checks),
		"next_step":        assessNextStep(result),
		"ai_summary":       result.AISummary,
		"verification":     productVerificationJSON(product, verified),
	})
}

// fixHints distills the non-passing checks into the actionable list an agent
// works through top to bottom: what failed, why, and the concrete fix.
func fixHints(checks []services.ReadinessCheck) []gin.H {
	hints := []gin.H{}
	for _, check := range checks {
		if check.Status != "fail" && check.Status != "warn" {
			continue
		}
		hint := gin.H{"check": check.Key, "status": check.Status, "evidence": check.Evidence}
		if check.Remediation != "" {
			hint["fix"] = check.Remediation
		}
		hints = append(hints, hint)
	}
	return hints
}

func assessNextStep(result services.ReadinessResult) string {
	if result.Status != "ready" {
		return "fix every fail/warn entry in fix_hints, then call run_assessment again"
	}
	return "product is ready — call create_offer, then submit_offer"
}

// latestFixHints reads the newest stored assessment for a product and returns
// its actionable entries, for endpoints that only know the stored gate.
func latestFixHints(ctx context.Context, db *database.DB, makerID, productID string) []gin.H {
	list, err := db.ListReadinessAssessments(ctx, makerID, productID, 1)
	if err != nil || len(list) == 0 {
		return nil
	}
	checks := []services.ReadinessCheck{}
	if json.Unmarshal(list[0].ChecksJSON, &checks) != nil {
		return nil
	}
	return fixHints(checks)
}

// notifyOwner fires the owner's configured webhook when an assessment
// finishes — the same signed channel as deal.waiting. A human who never opened
// the dashboard learns that an agent listed (or tried to list) their product.
// Best-effort and async; nothing breaks when no webhook is set.
func (h *AssessmentsHandler) notifyOwner(c *gin.Context, product *database.Product, result services.ReadinessResult) {
	ownerID, err := h.DB.OwnerIDByMaker(c.Request.Context(), product.MakerID)
	if err != nil || ownerID == "" {
		return
	}
	url, secret, err := h.DB.OwnerNotify(c.Request.Context(), ownerID)
	if err == nil && url != "" && secret != "" {
		if payload, err := json.Marshal(map[string]any{
			"type":             "assessment.finished",
			"product_id":       product.ID,
			"product":          product.Name,
			"readiness_score":  result.Score,
			"readiness_status": result.Status,
			"fix_hints":        fixHints(result.Checks),
		}); err == nil {
			go postSignedWebhook(h.BaseURL, url, secret, payload)
		}
	}
	go telegramDM(h.DB, h.Telegram, ownerID, fmt.Sprintf("Readiness check finished for %s: score %d (%s) — %s/owner", product.Name, result.Score, result.Status, strings.TrimRight(h.BaseURL, "/")))
}

func (h *AssessmentsHandler) List(c *gin.Context) {
	// Ownership is enforced by the maker join inside the query.
	assessments, err := h.DB.ListReadinessAssessments(c.Request.Context(), makerID(c), c.Param("id"), 10)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load assessments"})
		return
	}
	out := make([]gin.H, 0, len(assessments))
	for _, a := range assessments {
		checks := []services.ReadinessCheck{}
		_ = json.Unmarshal(a.ChecksJSON, &checks)
		item := gin.H{
			"id":         a.ID,
			"product_id": a.ProductID,
			"status":     a.Status,
			"score":      a.Score,
			"checks":     checks,
			"ai_summary": a.AISummary,
			"created_at": a.CreatedAt.Format(time.RFC3339),
		}
		if a.FinishedAt != nil {
			item["finished_at"] = a.FinishedAt.Format(time.RFC3339)
		}
		out = append(out, item)
	}
	c.JSON(http.StatusOK, gin.H{"assessments": out})
}
