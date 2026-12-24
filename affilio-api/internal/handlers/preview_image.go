package handlers

import (
	"errors"
	"net/http"
	"strings"

	"affilio-api/internal/preview"

	"github.com/gin-gonic/gin"
)

// Image is GET /api/preview/img?u=<encoded>. It proxies one allowlisted
// https image and refuses every other host with image_host.
func (h *PreviewHandler) Image(c *gin.Context) {
	ip := strings.TrimSpace(c.ClientIP())
	if ip == "" {
		ip = "unknown"
	}
	if h.ImageLimiter != nil && !h.ImageLimiter.Allow(ip) {
		writePreviewError(c, http.StatusTooManyRequests, "rate_limited", "too many previews", "")
		return
	}
	body, ctype, err := h.Fetch.FetchPreviewImage(c.Request.Context(), c.Query("u"), c.Query("page"))
	if err != nil {
		switch {
		case errors.Is(err, preview.ErrBlocked):
			writePreviewError(c, http.StatusBadRequest, "blocked_url", "that address is not public", "")
		case errors.Is(err, preview.ErrImageHost), errors.Is(err, preview.ErrInvalidURL):
			writePreviewError(c, http.StatusBadRequest, "image_host", "image host is not allowed", "")
		default:
			writePreviewError(c, http.StatusNotFound, "image_unavailable", "that image could not be read", "")
		}
		return
	}
	c.Header("Cache-Control", "public, max-age=45")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	c.Data(http.StatusOK, ctype, body)
}
