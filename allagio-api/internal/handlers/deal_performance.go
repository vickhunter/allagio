package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func (h *HostedHandler) ownerDealPerformance(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	group := c.DefaultQuery("group_by", "deal")
	if group != "deal" && group != "category" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "group_by must be deal or category."})
		return
	}

	to := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1)
	var err error
	if raw, present := c.GetQuery("to"); present {
		to, err = time.Parse(time.DateOnly, raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "End date must use YYYY-MM-DD."})
			return
		}
	}
	from := to.AddDate(0, 0, -30)
	if raw, present := c.GetQuery("from"); present {
		from, err = time.Parse(time.DateOnly, raw)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Start date must use YYYY-MM-DD."})
			return
		}
	}
	if !from.Before(to) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Start date must be before end date."})
		return
	}

	rows, err := h.DB.OwnerDealPerformance(c.Request.Context(), ownerFrom(c).ID, from, to, group == "category")
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	c.JSON(http.StatusOK, gin.H{"from": from.Format(time.DateOnly), "to": to.Format(time.DateOnly), "group_by": group, "rows": rows})
}
