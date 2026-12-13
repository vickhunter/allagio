package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

const PublicDomainRequired = "dev.allagio.public-domain-required"

func AddSignupGuidance(c *gin.Context, body map[string]any, code string) {
	body["code"] = code
	body["next"] = "POST /orp/join"
	body["docs"] = "/llms.txt"
	c.Writer.Header().Add("Link", `</llms.txt>; rel="alternate"; type="text/markdown"`)
}

func SignupFailure(c *gin.Context, status int, body gin.H) {
	if status >= http.StatusBadRequest && status < http.StatusInternalServerError {
		const useORPJoin = "dev.allagio.use-orp-join"
		AddSignupGuidance(c, body, useORPJoin)
	}
	c.JSON(status, body)
}

func abortAuthFailure(c *gin.Context, status int, body gin.H) {
	if c.FullPath() == "/v1/setup/settings" {
		SignupFailure(c, status, body)
		c.Abort()
		return
	}
	c.AbortWithStatusJSON(status, body)
}
