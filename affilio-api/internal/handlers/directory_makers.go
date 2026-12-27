package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"

	"affilio-api/internal/database"

	"github.com/gin-gonic/gin"
)

// DirectoryMakers is GET /v1/directory/makers. A listed offer does not list
// its party. Until a party's choice to be listed is recorded, the healthy
// public list is empty.
func (h *HostedHandler) DirectoryMakers(c *gin.Context) {
	h.emptyDirectory(c)
}

// DirectoryPublishers is GET /v1/directory/publishers. It follows the same
// rule as DirectoryMakers.
func (h *HostedHandler) DirectoryPublishers(c *gin.Context) {
	h.emptyDirectory(c)
}

func (h *HostedHandler) emptyDirectory(c *gin.Context) {
	if err := directoryReady(c.Request.Context(), h.DB); err != nil {
		log.Printf("directory unavailable: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "directory unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"items":       []any{},
		"next_cursor": nil,
		"total":       0,
	})
}

func directoryReady(ctx context.Context, db *database.DB) error {
	if db == nil || db.Pool == nil {
		return errors.New("directory unavailable")
	}
	var one int
	if err := db.Pool.QueryRow(ctx, `SELECT 1`).Scan(&one); err != nil {
		return err
	}
	if one != 1 {
		return errors.New("directory unavailable")
	}
	return nil
}
