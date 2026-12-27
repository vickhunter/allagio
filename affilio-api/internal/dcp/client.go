// Package dcp implements the Distribution Context Protocol surface: a typed
// client over the maker HTTP API and the MCP tool registry that exposes it to
// agents. The verb names and shapes here are DCP v0.1 (see docs/dcp/) —
// extracted from the working network, not designed apart from it.
package dcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

type Client struct {
	BaseURL       string
	MakerKey      string
	SiteKey       string // publisher-side verbs authenticate as a site
	HTTP          *http.Client
	Bearer        string
	ORPBearer     string
	Context       context.Context
	LaunchHeaders http.Header
}

func NewClient(baseURL, makerKey string) *Client {
	return &Client{
		BaseURL:  strings.TrimRight(baseURL, "/"),
		MakerKey: makerKey,
		HTTP:     &http.Client{Timeout: 30 * time.Second},
	}
}

// Do performs one maker-authenticated API call and returns the decoded JSON
// object. Paths are relative to the API root (e.g. "/v1/maker/products").
// A nil payload sends no body. Non-2xx responses come back as errors carrying
// the API's message.
func (c *Client) Do(method, path string, payload interface{}) (map[string]interface{}, error) {
	return c.request(method, path, payload, "X-Maker-Key", c.MakerKey)
}

// DoListing performs one call on the owner's listings, as the joined agent or,
// without one, as the site.
func (c *Client) DoListing(method, path string, payload interface{}) (map[string]interface{}, error) {
	if c.Bearer == "" && c.ORPBearer == "" && c.SiteKey != "" {
		return c.DoSite(method, path, payload)
	}
	return c.Do(method, path, payload)
}

// joinedAgentPath reports a route that takes the token of join_agent.
func joinedAgentPath(path string) bool {
	return slices.ContainsFunc([]string{"/orp", "/v1/spaces", "/v1/requests", "/v1/party-claims"}, func(prefix string) bool {
		return strings.HasPrefix(path, prefix)
	})
}

// DoSite performs one publisher-authenticated API call (site key).
func (c *Client) DoSite(method, path string, payload interface{}) (map[string]interface{}, error) {
	if c.SiteKey == "" && c.Bearer == "" {
		return nil, fmt.Errorf("publisher verbs need a site key: set %s (the Allagio site api key)", EnvSiteKey)
	}
	return c.request(method, path, payload, "X-API-Key", c.SiteKey)
}

func (c *Client) request(method, path string, payload interface{}, authHeader, authKey string) (map[string]interface{}, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(encoded)
	}
	ctx := c.Context
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return nil, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method == http.MethodPost && req.URL.Path == "/v1/placements" {
		for _, key := range []string{"User-Agent", "X-Allagio-Team-Test"} {
			if value := c.LaunchHeaders.Get(key); value != "" {
				req.Header.Set(key, value)
			}
		}
	}
	if authKey != "" {
		req.Header.Set(authHeader, authKey)
	}
	bearer := c.Bearer
	if bearer == "" && joinedAgentPath(path) {
		bearer = c.ORPBearer
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	out := map[string]interface{}{}
	if len(raw) > 0 {
		if method == http.MethodGet && req.URL.Path == "/v1/offers" {
			decoder := json.NewDecoder(bytes.NewReader(raw))
			decoder.UseNumber()
			err = decoder.Decode(&out)
		} else {
			err = json.Unmarshal(raw, &out)
		}
		if err != nil {
			return nil, fmt.Errorf("unexpected response (%d): %s", resp.StatusCode, truncate(string(raw), 200))
		}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if problemDetails(out) {
			return out, fmt.Errorf("%s", strings.TrimSpace(string(raw)))
		}
		reason, message := errorDetail(out)
		if message == "" {
			message = fmt.Sprintf("request failed with status %d", resp.StatusCode)
		}
		message += fixHintText(out)
		if reason != "" {
			return out, fmt.Errorf("%s: %s (%d)", reason, message, resp.StatusCode)
		}
		return out, fmt.Errorf("%s (%d)", message, resp.StatusCode)
	}
	return out, nil
}

func errorDetail(out map[string]interface{}) (reason, message string) {
	if body, ok := out["body"].(map[string]interface{}); ok && out["type"] == "error" {
		reason, _ = body["code"].(string)
		message, _ = body["message"].(string)
		return reason, message
	}
	reason, _ = out["reason"].(string)
	message, _ = out["message"].(string)
	if message == "" {
		message, _ = out["error"].(string)
	}
	return reason, message
}

func fixHintText(out map[string]interface{}) string {
	hints, _ := out["fix_hints"].([]interface{})
	var text strings.Builder
	for _, item := range hints {
		hint, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		fmt.Fprintf(&text, "\n- %v (%v)", hint["check"], hint["status"])
		for _, key := range []string{"evidence", "fix"} {
			if value, _ := hint[key].(string); value != "" {
				fmt.Fprintf(&text, " %s: %s", key, value)
			}
		}
	}
	if text.Len() == 0 {
		return ""
	}
	return "\nfix_hints:" + text.String() + "\n"
}

func problemDetails(out map[string]interface{}) bool {
	raw, ok := out["errors"].([]interface{})
	if !ok || len(raw) == 0 {
		return false
	}
	first, ok := raw[0].(map[string]interface{})
	if !ok {
		return false
	}
	code, _ := first["code"].(string)
	return code != ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
