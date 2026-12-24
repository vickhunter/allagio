package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// IsMCPClientOrigin keeps preflight and the hosted transport's Origin check in sync.
func IsMCPClientOrigin(origin string) bool {
	return origin == "https://claude.ai" || origin == "https://chatgpt.com"
}

func CORS(allowedOrigins string) gin.HandlerFunc {
	trimmed := strings.TrimSpace(allowedOrigins)
	allowAll := trimmed == "" || trimmed == "*"
	allowed := map[string]struct{}{}
	if !allowAll {
		for _, origin := range strings.Split(trimmed, ",") {
			o := strings.TrimSpace(origin)
			if o != "" {
				allowed[o] = struct{}{}
			}
		}
	}

	return func(c *gin.Context) {
		hostedMCP := c.Request.URL.Path == "/mcp"
		origin := c.GetHeader("Origin")
		// ORP discovery, suggest, join and slots are credential-free and must be
		// readable from any page, including when the request has no Origin
		// and when ALLOWED_ORIGINS is a restricted list. The envelope at
		// POST /orp is not in this set.
		if orpOpen(c.Request.URL.Path) {
			c.Header("Access-Control-Allow-Origin", "*")
			c.Header("Cache-Control", "no-store")
		} else if hostedMCP && origin == "" {
			c.Header("Access-Control-Allow-Origin", "*")
			c.Header("Vary", "Origin")
		} else if origin != "" {
			if allowAll {
				c.Header("Access-Control-Allow-Origin", "*")
			} else if _, ok := allowed[origin]; ok || (hostedMCP && IsMCPClientOrigin(origin)) {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
			}
		}

		headers := "Content-Type,X-API-Key,X-Admin-Key,Authorization,X-Requested-With,X-Allagio-Team-Test"
		if hostedMCP {
			headers += ",Mcp-Session-Id,MCP-Protocol-Version"
			c.Header("Access-Control-Expose-Headers", "Mcp-Session-Id")
		}
		c.Header("Access-Control-Allow-Methods", "GET,POST,PATCH,DELETE,OPTIONS")
		c.Header("Access-Control-Allow-Headers", headers)
		c.Header("Access-Control-Max-Age", "86400")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func orpOpen(path string) bool {
	if strings.HasPrefix(path, "/slots/") {
		return true
	}
	switch path {
	case "/.well-known/orp.json", "/orp/suggest", "/orp/join":
		return true
	default:
		return false
	}
}
