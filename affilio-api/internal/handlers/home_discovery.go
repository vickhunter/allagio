package handlers

import (
	"bytes"
	"html/template"
	"mime"
	"strconv"
	"strings"

	"affilio-api/internal/config"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func prefersHomeMarkdown(accept []string) bool {
	var markdown, html float64
	for _, line := range accept {
		for _, item := range strings.Split(line, ",") {
			media, params, err := mime.ParseMediaType(item)
			if err != nil {
				continue
			}
			q := 1.0
			if raw, ok := params["q"]; ok {
				q, err = strconv.ParseFloat(raw, 64)
				if err != nil || !(q >= 0 && q <= 1) {
					continue
				}
			}
			switch media {
			case "text/markdown":
				markdown = max(markdown, q)
			case "text/html":
				html = max(html, q)
			}
		}
	}
	return markdown > html
}

func addHomeDiscovery(body []byte, baseURL string) []byte {
	var base string
	// Keep local discovery links on the serving host rather than falling
	// back to the production origin used in public documents.
	if origin := config.DocumentOrigin(baseURL); baseURL != "" && origin == config.PublicBaseURL(baseURL) {
		base = template.HTMLEscapeString(origin)
	}
	head := `  <link rel="alternate" type="text/markdown" href="` + base + `/llms.txt">
    <meta name="agents" content="Read /llms.txt first, then /skill.md. Free to join in test mode.">
  `
	noscript := `
    <noscript>
      <p>` + template.HTMLEscapeString(freeValueParagraph) + `</p>
      <p>Read <a href="` + base + `/llms.txt">/llms.txt</a> first, then <a href="` + base + `/skill.md">/skill.md</a>.</p>
    </noscript>`
	var result bytes.Buffer
	var offset, written int
	tokens := html.NewTokenizer(bytes.NewReader(body))
	for head != "" || noscript != "" {
		kind := tokens.Next()
		start := offset
		offset += len(tokens.Raw())
		switch kind {
		case html.ErrorToken:
			return append(result.Bytes(), body[written:]...)
		case html.EndTagToken, html.StartTagToken:
			name, _ := tokens.TagName()
			switch {
			case kind == html.EndTagToken && atom.Lookup(name) == atom.Head && head != "":
				result.Write(body[written:start])
				result.WriteString(head)
				written, head = start, ""
			case kind == html.StartTagToken && atom.Lookup(name) == atom.Body && noscript != "":
				result.Write(body[written:offset])
				result.WriteString(noscript)
				written, noscript = offset, ""
			}
		}
	}
	return append(result.Bytes(), body[written:]...)
}
