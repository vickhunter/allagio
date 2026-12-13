package handlers

import (
	"log"
	"net"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

var railwayEdgePeers = struct {
	sync.Mutex
	seen map[string]struct{}
}{seen: make(map[string]struct{})}

func logRailwayEdgePeer(peer, source string) {
	ip := net.ParseIP(peer)
	if ip == nil {
		return
	}
	peer = ip.String()
	railwayEdgePeers.Lock()
	defer railwayEdgePeers.Unlock()
	if _, seen := railwayEdgePeers.seen[peer]; seen || len(railwayEdgePeers.seen) >= 64 {
		return
	}
	railwayEdgePeers.seen[peer] = struct{}{}
	log.Printf("event=railway_edge_peer peer=%s client_ip_source=%s", peer, source)
}

func (h *AgentEntry) trustedClientIP(c *gin.Context) string {
	return trustedClientIP(c, h.TrustedPlatform, h.Render, h.Railway, h.TrustedProxies, h.DB != nil && h.DB.PayoutPolicy.Live)
}

func trustedClientIP(c *gin.Context, trustedPlatform string, render, railway bool, trustedProxies string, livePayouts bool) string {
	// Railway does not authenticate the edge to the app. Accept that
	// ambiguity only in test mode and only without an explicit allowlist.
	testEdge := railway && !livePayouts && strings.TrimSpace(strings.ReplaceAll(trustedProxies, ",", "")) == ""
	if (railway || livePayouts) && !testEdge && !proxyPeerAllowed(c.RemoteIP(), trustedProxies) {
		return c.RemoteIP()
	}
	address := func(ip, source string) string {
		if testEdge && ip != "" {
			logRailwayEdgePeer(c.RemoteIP(), source)
		}
		return ip
	}
	if header := strings.TrimSpace(trustedPlatform); header != "" {
		if ip := rightmostForwardedIP(c.GetHeader(header)); ip != "" {
			return address(ip, "trusted-platform")
		}
		return c.RemoteIP()
	} else if railway {
		// Railway's public HTTP edge overwrites both headers. Its documented
		// client address is X-Real-IP; fall back to the rightmost XFF hop
		// only if X-Real-IP is absent. Private/TCP paths don't get this cleanup.
		if realIP := strings.TrimSpace(c.GetHeader("X-Real-IP")); realIP != "" {
			if net.ParseIP(realIP) != nil {
				return address(realIP, "x-real-ip")
			}
			if livePayouts {
				return c.RemoteIP()
			}
			return ""
		}
		if ip := rightmostHeaderIP(c, "X-Forwarded-For"); ip != "" {
			return address(ip, "x-forwarded-for")
		}
		if livePayouts {
			return c.RemoteIP()
		}
		return ""
	}
	if render {
		// Render appends the client address; ignore caller-supplied hops.
		if ip := rightmostHeaderIP(c, "X-Forwarded-For"); ip != "" {
			return address(ip, "x-forwarded-for")
		}
	}
	if livePayouts {
		return c.RemoteIP()
	}
	return ""
}

func proxyPeerAllowed(remote, trustedProxies string) bool {
	peer := net.ParseIP(remote)
	if peer == nil {
		return false
	}
	for _, item := range strings.Split(trustedProxies, ",") {
		proxy := strings.TrimSpace(item)
		if proxy == "" {
			continue
		}
		if peer.Equal(net.ParseIP(proxy)) {
			return true
		}
		if _, network, err := net.ParseCIDR(proxy); err == nil && network.Contains(peer) {
			return true
		}
	}
	return false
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
