package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"affilio-api/internal/database"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/idna"
)

type UserProgramsHandler struct {
	DB *database.DB
}

type userProgramCreateRequest struct {
	Name   string  `json:"name"`
	Domain string  `json:"domain"`
	Link   *string `json:"affiliate_link"`
}

type importRequest struct {
	Detections []struct {
		URL          string `json:"url"`
		Domain       string `json:"domain"`
		IsAffiliate  bool   `json:"is_affiliate"`
		ProgramGuess string `json:"program_guess"`
	} `json:"detections"`
}

func (h *UserProgramsHandler) List(c *gin.Context) {
	siteID := c.GetString("site_id")
	programs, err := h.DB.ListUserPrograms(c.Request.Context(), siteID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"programs": programs})
}

func userProgramURLHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || strings.HasSuffix(u.Host, ":") {
		return ""
	}
	host, err := idna.Lookup.ToASCII(u.Hostname())
	// A fully qualified DNS name can end in a single root dot.
	host = strings.TrimSuffix(host, ".")
	if err != nil || strings.Trim(host, ".") != host || !validHost(host) {
		return ""
	}
	if port := u.Port(); port != "" {
		if !numericPort(port) {
			return ""
		}
		host += ":" + port
	}
	return host
}

func userProgramDomain(raw string) string {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	return database.NormalizeDomain(userProgramURLHost(raw))
}

func (h *UserProgramsHandler) Create(c *gin.Context) {
	reject := func(field, message string) {
		c.JSON(http.StatusBadRequest, gin.H{"error": message, "field": field})
	}
	body, err := readJSONBody(c, 32<<10)
	if err != nil || !utf8.Valid(body) {
		reject("body", "expected a JSON object up to 32 KiB")
		return
	}
	// An omitted link defaults to empty, but explicit JSON null is invalid.
	req := &userProgramCreateRequest{Link: new(string)}
	if err := json.Unmarshal(body, &req); err != nil || req == nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) && typeErr.Field != "" {
			reject(strings.ToLower(typeErr.Field), "expected a string")
			return
		}
		reject("body", "expected a single JSON object")
		return
	}
	if req.Link == nil {
		reject("affiliate_link", "expected a string")
		return
	}
	for field, value := range map[string]string{"name": req.Name, "domain": req.Domain, "affiliate_link": *req.Link} {
		if strings.ContainsRune(value, '\x00') {
			reject(field, "must not contain NUL characters")
			return
		}
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > 255 {
		reject("name", "name must be 1 to 255 characters")
		return
	}
	domain := userProgramDomain(req.Domain)
	if len(domain) > 255 || !validDomain(domain) {
		reject("domain", "a valid domain is required")
		return
	}
	link := strings.TrimSpace(*req.Link)
	if link != "" {
		if userProgramURLHost(link) == "" || strings.Contains(link, " ") || utf8.RuneCountInString(link) > 512 {
			reject("affiliate_link", "expected an HTTP or HTTPS URL up to 512 characters")
			return
		}
	}
	siteID := c.GetString("site_id")
	id, err := h.DB.CreateUserProgram(c.Request.Context(), siteID, name, domain, link)
	if isUniqueViolation(err) {
		reject("domain", "a program for this domain already exists")
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "create failed"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (h *UserProgramsHandler) Delete(c *gin.Context) {
	siteID := c.GetString("site_id")
	if err := h.DB.DeleteUserProgram(c.Request.Context(), siteID, c.Param("id")); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *UserProgramsHandler) Import(c *gin.Context) {
	var req importRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	siteID := c.GetString("site_id")
	imported := 0
	for _, det := range req.Detections {
		if !det.IsAffiliate || det.Domain == "" {
			continue
		}
		name := det.ProgramGuess
		if name == "" {
			name = det.Domain
		}
		_, err := h.DB.UpsertUserProgram(c.Request.Context(), siteID, name, det.Domain, det.ProgramGuess, det.URL)
		if err == nil {
			imported += 1
		}
	}
	c.JSON(http.StatusOK, gin.H{"status": "imported", "count": imported})
}
