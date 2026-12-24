package handlers

import (
	"net/http"
	"strings"

	"affilio-api/internal/dcp"
	"github.com/gin-gonic/gin"
)

// ServeMCPServerCard publishes the MCP server card at
// /.well-known/mcp/server-card.json. Identity fields come from the same
// registry document as server.json. Tool names come from the tool registry.
func ServeMCPServerCard(publicBase string) gin.HandlerFunc {
	return func(c *gin.Context) {
		base := discoveryBase(c, publicBase)
		tools := dcp.CatalogToolNames()
		auth := gin.H{
			"type": "bearer",
			"bearer": gin.H{
				"header":       "Authorization",
				"join":         base + "/orp/join",
				"agent_tokens": base + "/v1/agent-tokens",
			},
		}
		if strings.TrimSpace(publicBase) != "" {
			auth["oauth"] = gin.H{
				"resource":             base + "/.well-known/oauth-protected-resource/mcp",
				"authorization_server": base + "/.well-known/oauth-authorization-server",
			}
		}
		c.JSON(http.StatusOK, gin.H{
			"name":        dcp.RegistryName,
			"description": dcp.RegistryDescription,
			"version":     dcp.RegistryVersion,
			"endpoint":    base + "/mcp",
			"transport":   dcp.RegistryTransport,
			"auth":        auth,
			"tools":       tools,
			"repository": gin.H{
				"url":    dcp.RegistryRepository,
				"source": dcp.RegistrySource,
			},
		})
	}
}
