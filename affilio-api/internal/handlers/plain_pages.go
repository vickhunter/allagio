package handlers

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// plainPages answer common questions about Allagio, for people and agents.
// Each one has a Markdown twin.
var plainPages = []string{"about", "answers/get-customers", "answers/earn-from-content", "answers/agent-deals"}

const unknownCount = "unknown"

func (h *HostedHandler) mountPlainPages(r gin.IRoutes) {
	for _, name := range plainPages {
		page := func(c *gin.Context) { h.servePlainPage(c, name+"/index.html") }
		text := func(c *gin.Context) { h.servePlainPage(c, name+".md") }
		r.GET("/"+name, page)
		r.GET("/"+name+"/", page)
		r.GET("/"+name+".md", text)
		r.HEAD("/"+name+".md", text)
	}
}

func plainPageText(address string) bool {
	name, isText := strings.CutSuffix(strings.TrimPrefix(address, "/"), ".md")
	return isText && slices.Contains(plainPages, name)
}

// servePlainAsset serves a plain page under the asset directory, where the
// file server would send it without the counts.
func (h *HostedHandler) servePlainAsset(c *gin.Context) bool {
	address, ok := strings.CutPrefix(path.Clean(c.Request.URL.Path), "/landing-v9/")
	if !ok {
		return false
	}
	name := strings.TrimSuffix(address, "/index.html")
	switch {
	case slices.Contains(plainPages, name):
		h.servePlainPage(c, name+"/index.html")
	case plainPageText(address):
		h.servePlainPage(c, address)
	default:
		return false
	}
	return true
}

func (h *HostedHandler) servePlainPage(c *gin.Context, file string) {
	body, err := os.ReadFile(filepath.Join(h.AssetsPath, "landing-v9", filepath.FromSlash(file)))
	if err != nil {
		http.NotFound(c.Writer, c.Request)
		return
	}
	contentType := "text/html; charset=utf-8"
	if strings.HasSuffix(file, ".md") {
		contentType = "text/markdown; charset=utf-8"
	}
	writeMethodBody(c, http.StatusOK, contentType, []byte(h.withCounts(c, string(body))))
}

// withCounts fills in what is listed at this moment.
func (h *HostedHandler) withCounts(c *gin.Context, text string) string {
	places, requests, offers, programs := unknownCount, unknownCount, unknownCount, unknownCount
	if h.DB != nil {
		if counts, err := h.DB.PublicStats(c.Request.Context(), time.Now()); err == nil {
			places = strconv.FormatInt(counts.Places, 10)
			requests = strconv.FormatInt(counts.Requests, 10)
			offers = strconv.FormatInt(counts.OwnerOffers, 10)
			programs = strconv.FormatInt(counts.Programs, 10)
		}
	}
	return strings.NewReplacer(
		"%LISTED_PLACES%", places,
		"%OPEN_REQUESTS%", requests,
		"%OWNER_OFFERS%", offers,
		"%COLLECTED_PROGRAMS%", programs,
	).Replace(text)
}
