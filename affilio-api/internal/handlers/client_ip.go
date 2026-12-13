package handlers

import (
	"net"
	"strings"

	"github.com/gin-gonic/gin"
)

func (h *AgentEntry) trustedClientIP(c *gin.Context) string {
	return trustedClientIP(c, h.TrustedPlatform, h.Render, h.Railway, h.TrustedProxies)
}

func trustedClientIP(c *gin.Context, trustedPlatform string, render, railway bool, trustedProxies string) string {
	if header := strings.TrimSpace(trustedPlatform); header != "" {
		if ip := rightmostForwardedIP(c.GetHeader(header)); ip != "" {
			return ip
		}
	} else if railway {
		if !railwayProxyAllowed(c.RemoteIP(), trustedProxies) {
			return ""
		}
		// Railway's public HTTP edge overwrites both headers. Its documented
		// client address is X-Real-IP; fall back to the rightmost XFF hop
		// only if X-Real-IP is absent. Private/TCP paths don't get this cleanup.
		if realIP := strings.TrimSpace(c.GetHeader("X-Real-IP")); realIP != "" {
			if net.ParseIP(realIP) != nil {
				return realIP
			}
			return ""
		}
		return rightmostHeaderIP(c, "X-Forwarded-For")
	}
	if render {
		// Render appends the client address; ignore caller-supplied hops.
		return rightmostHeaderIP(c, "X-Forwarded-For")
	}
	return ""
}

func railwayProxyAllowed(remote, trustedProxies string) bool {
	peer := net.ParseIP(remote)
	hasProxies := false
	for _, item := range strings.Split(trustedProxies, ",") {
		proxy := strings.TrimSpace(item)
		if proxy == "" {
			continue
		}
		hasProxies = true
		if peer != nil && peer.Equal(net.ParseIP(proxy)) {
			return true
		}
		if _, network, err := net.ParseCIDR(proxy); err == nil && network.Contains(peer) {
			return true
		}
	}
	// Railway doesn't publish stable CIDRs for its HTTP edge.
	return !hasProxies
}

func rightmostHeaderIP(c *gin.Context, name string) string {
	values := c.Request.Header.Values(name)
	if len(values) == 0 {
		return ""
	}
	return rightmostForwardedIP(values[len(values)-1])
}

func socketClientIP(c *gin.Context) string {
	if ip := strings.TrimSpace(c.RemoteIP()); ip != "" {
		return ip
	}
	return "unknown"
}

func rightmostForwardedIP(header string) string {
	candidate := strings.TrimSpace(header[strings.LastIndex(header, ",")+1:])
	if net.ParseIP(candidate) == nil {
		return ""
	}
	return candidate
}
