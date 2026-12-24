package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"affilio-api/internal/database"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func (h *OfferReviewHandler) ApproveStep(c *gin.Context) {
	row, err := h.DB.GetStepApproval(c.Request.Context(), c.Param("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "approval not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "approval unavailable"})
		return
	}
	if row.Status != "pending" {
		c.JSON(http.StatusConflict, gin.H{"error": "approval is not waiting", "status": row.Status})
		return
	}
	waits, err := h.DB.StepWaitsForOwner(c.Request.Context(), row)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "approval unavailable"})
		return
	}
	if waits {
		c.JSON(http.StatusForbidden, gin.H{"error": "the owner of this account answers this", "reason": "owner_approval"})
		return
	}
	result, done, err := h.approveStep(c, row)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "approval failed"})
		return
	}
	if !done {
		c.JSON(http.StatusConflict, gin.H{"error": "approval is not waiting"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "approved", "approval_id": row.ID, "step": row.Step, "result": result})
}

// approveStep records the yes and runs the step. It is false when someone
// answered first. A step that fails goes back to waiting.
func (h *OfferReviewHandler) approveStep(c *gin.Context, row database.StepApproval) (map[string]any, bool, error) {
	ctx := context.WithoutCancel(c.Request.Context())
	if done, err := h.DB.AnswerStep(ctx, row.ID, true); err != nil || !done {
		return nil, false, err
	}
	result, err := h.executeStepApproval(c, row)
	if err != nil {
		return nil, false, errors.Join(err, h.DB.ReopenStep(ctx, row.ID))
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, false, err
	}
	return result, true, h.DB.FinishStep(ctx, row.ID, raw)
}

func (h *OfferReviewHandler) executeStepApproval(c *gin.Context, row database.StepApproval) (map[string]any, error) {
	var payload map[string]any
	if err := json.Unmarshal(row.Payload, &payload); err != nil {
		return nil, err
	}
	switch row.Step {
	case database.StepSiteSignup:
		return approveSignup(c, h.DB, payload)
	case database.StepOfferMatch:
		return h.approveMatch(c, row.SiteID, payload)
	case database.StepLinkChange:
		return approveLink(c, h.DB, row.SiteID, payload)
	case database.StepPayout:
		return approvePayout(c, h.DB, row.SiteID, payload)
	default:
		return nil, errors.New("unsupported step")
	}
}

func approveSignup(c *gin.Context, db *database.DB, payload map[string]any) (map[string]any, error) {
	kind, _ := payload["kind"].(string)
	if kind == "agent_account" {
		return approveAgentAccount(c, db, payload)
	}
	if kind == "owner_account" {
		return approveOwnerAccount(c, db, payload)
	}
	domain, _ := payload["domain"].(string)
	name, _ := payload["name"].(string)
	apiKey, err := generateAPIKey()
	if err != nil {
		return nil, err
	}
	siteID, err := db.CreateSite(c.Request.Context(), services.HashAPIKey(apiKey), services.KeyPrefix(apiKey), domain, name)
	if err != nil {
		return nil, err
	}
	token, err := db.EnsureSiteVerificationToken(c.Request.Context(), siteID)
	if err != nil {
		return nil, err
	}
	body := map[string]any{"site_id": siteID, "api_key": apiKey, "verification_token": token, "verified": false}
	pluginKey, issued, err := mintPluginKey(c.Request.Context(), db, siteID)
	if err != nil {
		return nil, err
	}
	if issued {
		body["plugin_key"] = pluginKey
	}
	return body, nil
}

func approveOwnerAccount(c *gin.Context, db *database.DB, payload map[string]any) (map[string]any, error) {
	ownerID, _ := payload["owner_id"].(string)
	domain, _ := payload["domain"].(string)
	if ownerID == "" || domain == "" {
		return nil, errors.New("owner account payload incomplete")
	}
	var owner database.Owner
	err := db.Pool.QueryRow(c.Request.Context(), `SELECT id::text, email, name FROM owners WHERE id=$1`, ownerID).Scan(&owner.ID, &owner.Email, &owner.Name)
	if err != nil {
		return nil, err
	}
	key, err := randomToken()
	if err != nil {
		return nil, err
	}
	if err = db.CreateOwnerAccount(c.Request.Context(), &owner, "publisher", domain, services.HashAPIKey(key), services.KeyPrefix(key)); err != nil {
		return nil, err
	}
	var siteID string
	if err = db.Pool.QueryRow(c.Request.Context(), `SELECT COALESCE(site_id::text,'') FROM owners WHERE id=$1`, ownerID).Scan(&siteID); err != nil {
		return nil, err
	}
	return map[string]any{"site_id": siteID, "owner_id": ownerID}, nil
}

func approveAgentAccount(c *gin.Context, db *database.DB, payload map[string]any) (map[string]any, error) {
	role, _ := payload["role"].(string)
	name, _ := payload["name"].(string)
	email, _ := payload["email"].(string)
	domain, _ := payload["domain"].(string)
	source, _ := payload["source"].(string)
	subject, err := randomToken()
	if err != nil {
		return nil, err
	}
	siteKey, err := generateAPIKey()
	if err != nil {
		return nil, err
	}
	makerKey, err := generateAPIKey()
	if err != nil {
		return nil, err
	}
	pluginKey, pluginHash, pluginPrefix := "", "", ""
	if role == "publisher" {
		pluginKey, err = generateAPIKey()
		if err != nil {
			return nil, err
		}
		pluginHash = services.HashAPIKey(pluginKey)
		pluginPrefix = services.KeyPrefix(pluginKey)
	}
	account, err := db.CreateAgentOnlyAccount(c.Request.Context(), "agent:"+subject, email, name, database.NormalizeAttributionSource(source), role, domain, services.HashAPIKey(siteKey), services.KeyPrefix(siteKey), services.HashAPIKey(makerKey), services.KeyPrefix(makerKey), pluginHash, pluginPrefix)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"owner_id": account.OwnerID, "role": role}
	if role == "publisher" {
		out["site_id"] = account.SiteID
		out["api_key"] = siteKey
		out["plugin_key"] = pluginKey
		out["verification_token"] = account.VerificationToken
	} else {
		out["maker_id"] = account.MakerID
		out["api_key"] = makerKey
	}
	return out, nil
}

func (h *OfferReviewHandler) approveMatch(c *gin.Context, siteID string, payload map[string]any) (map[string]any, error) {
	text, _ := payload["context"].(string)
	includeAdjacent, _ := payload["include_adjacent"].(bool)
	c.Set("site_id", siteID)
	placements := &PlacementsHandler{DB: h.DB, RequireVerifiedConnection: h.RequireVerifiedConnection}
	found, err := placements.opportunities(c, text, includeAdjacent)
	if err != nil {
		return nil, err
	}
	result := gin.H{"status": "matched", "opportunities": found.items, "reason": found.reason}
	if includeAdjacent {
		result = found.response()
	}
	if payload["include_a2ui"] == true {
		result["a2ui_surfaces"] = placements.opportunitySurfaces(c.Request.Context(), found.items)
	}
	return result, nil
}

func approveLink(c *gin.Context, db *database.DB, siteID string, payload map[string]any) (map[string]any, error) {
	offerID, _ := payload["offer_id"].(string)
	code, err := generateTrackingCode()
	if err != nil {
		return nil, err
	}
	campaignID, code, err := db.JoinOffer(c.Request.Context(), offerID, siteID, code)
	if err != nil {
		return nil, err
	}
	return map[string]any{"campaign_id": campaignID, "offer_id": offerID, "tracking_code": code, "tracked_link": "/v1/go/" + code}, nil
}

func approvePayout(c *gin.Context, db *database.DB, siteID string, payload map[string]any) (map[string]any, error) {
	action, _ := payload["action"].(string)
	switch action {
	case "confirm_received":
		payoutID, _ := payload["payout_id"].(string)
		ok, err := db.ConfirmPayoutReceived(c.Request.Context(), siteID, payoutID)
		if err != nil || !ok {
			return nil, errors.New("payout not awaiting receipt confirmation")
		}
		return map[string]any{"status": "received", "payout_id": payoutID}, nil
	case "mark_paid":
		payoutID, _ := payload["payout_id"].(string)
		ref, _ := payload["provider_reference"].(string)
		ok, err := db.MarkPayoutPaid(c.Request.Context(), payoutID, ref)
		if err != nil || !ok {
			return nil, errors.New("payout not pending")
		}
		refBucket, caller := payoutLaunchSource(c, payload)
		noteLaunchPaymentFor(c, db, payoutID, refBucket, caller)
		return map[string]any{"status": "paid", "payout_id": payoutID}, nil
	case "save_profile":
		instructions, _ := payload["instructions"].(string)
		if err := db.SavePayoutInstructions(c.Request.Context(), siteID, instructions); err != nil {
			return nil, err
		}
		return map[string]any{"saved": true}, nil
	case "report_payment":
		payoutID, _ := payload["payout_id"].(string)
		makerID, _ := payload["maker_id"].(string)
		ref, _ := payload["reference"].(string)
		ok, err := db.ReportMerchantPayment(c.Request.Context(), makerID, payoutID, ref)
		if err != nil || !ok {
			return nil, errors.New("payout not pending")
		}
		refBucket, caller := payoutLaunchSource(c, payload)
		noteLaunchPaymentFor(c, db, payoutID, refBucket, caller)
		return map[string]any{"status": "payment_reported", "payout_id": payoutID}, nil
	case "batch":
		currency, _ := payload["currency"].(string)
		makerID, _ := payload["maker_id"].(string)
		paymentMode, _ := payload["payment_mode"].(string)
		if siteID == "" {
			siteID, _ = payload["site_id"].(string)
		}
		payoutID, created, err := db.FulfillBatchPayout(c.Request.Context(), siteID, currency, makerID, paymentMode)
		if err != nil {
			return nil, err
		}
		return map[string]any{"payout_id": payoutID, "created": created}, nil
	default:
		return nil, errors.New("unsupported payout action")
	}
}
