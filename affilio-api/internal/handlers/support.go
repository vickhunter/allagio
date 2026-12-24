package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func serveSupport(c *gin.Context) {
	setPublicDocHeaders(c)
	writeMethodBody(c, http.StatusOK, "text/html; charset=utf-8", []byte(supportPage))
}

const supportPage = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Allagio support</title>
<style>
body { margin: 0 auto; max-width: 48rem; padding: 3rem 1.25rem; background: #f8f5ee; color: #232720; font: 1rem/1.6 system-ui, sans-serif; }
h1 { font-size: clamp(2.5rem, 6vw, 3.75rem); line-height: 1.1; letter-spacing: -.04em; }
a { color: #2352c9; text-underline-offset: .2em; }
</style>
</head>
<body>
<main>
<h1>Allagio support</h1>
<p>To ask a question or report a problem, <a href="https://github.com/vickhunter/allagio/issues">open an issue on GitHub</a>.</p>
<p>For endpoints and request formats, see the <a href="/docs">API reference</a>.</p>
</main>
</body>
</html>
`
