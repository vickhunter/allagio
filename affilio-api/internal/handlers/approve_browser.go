package handlers

import (
	"bytes"
	"cmp"
	"net/http"
	"net/url"

	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

const approvalUnavailable = "Your approval could not be recorded. Try again in a moment."

// bufferedWriter keeps the status and body of an answer instead of sending it.
type bufferedWriter struct {
	gin.ResponseWriter
	status int
	body   bytes.Buffer
}

func (w *bufferedWriter) WriteHeader(status int)            { w.status = status }
func (w *bufferedWriter) WriteHeaderNow()                   {}
func (w *bufferedWriter) Write(data []byte) (int, error)    { return w.body.Write(data) }
func (w *bufferedWriter) WriteString(s string) (int, error) { return w.body.WriteString(s) }
func (w *bufferedWriter) Status() int                       { return w.status }
func (w *bufferedWriter) Size() int                         { return w.body.Len() }
func (w *bufferedWriter) Written() bool                     { return w.body.Len() > 0 }

func bufferAnswer(c *gin.Context, handle gin.HandlerFunc) *bufferedWriter {
	sent := c.Writer
	defer func() { c.Writer = sent }()
	buffered := &bufferedWriter{ResponseWriter: sent, status: http.StatusOK}
	c.Writer = buffered
	handle(c)
	return buffered
}

// approveInBrowser answers the approval form with a page. Agents and scripts
// get the same answer as JSON from approveOwnerPost.
func (h *ORPHost) approveInBrowser(c *gin.Context) {
	buffered := bufferAnswer(c, h.approveOwnerPost)
	c.Writer.Header().Del("Content-Type")

	answer, _ := decodeObject(buffered.body.Bytes())
	if buffered.status != http.StatusOK {
		writeHTML(c, buffered.status, orp.ApproveRefusedPage(refusalMessage(answer)))
		return
	}
	page := "/owner/deals"
	if dealID, _ := answer["deal"].(string); dealID != "" {
		page += "/" + url.PathEscape(dealID)
	}
	c.Redirect(http.StatusSeeOther, page)
}

func refusalMessage(answer map[string]any) string {
	message, _ := answer["message"].(string)
	body, _ := answer["body"].(map[string]any)
	nested, _ := body["message"].(string)
	return cmp.Or(message, nested, approvalUnavailable)
}
