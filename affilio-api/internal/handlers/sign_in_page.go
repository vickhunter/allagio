package handlers

import (
	"html/template"
	"strings"

	"affilio-api/internal/database"

	"github.com/gin-gonic/gin"
)

type signInStep string

const (
	stepStart   signInStep = ""
	stepCode    signInStep = "code"
	stepConfirm signInStep = "confirm"
	stepRenew   signInStep = "renew"
	stepUnsent  signInStep = "unsent"
	stepFailed  signInStep = "failed"
)

type signInNotice struct{ Title, Text, Tone string }

var (
	noticeCancelled  = signInNotice{Text: "Sign-in was cancelled, or it took too long. Nothing was changed."}
	noticeUnverified = signInNotice{Text: "We couldn’t confirm your email address. Check that it is verified where you signed in, then try again."}

	noticeSent    = signInNotice{"A new code is on its way.", "Use the one in the newest email.", "good"}
	noticeWrong   = signInNotice{"That code isn’t right.", "Check the email and type it again.", "bad"}
	noticeExpired = signInNotice{Title: "That code no longer works.", Text: "It ran out, or there were too many tries."}
	noticeWait    = signInNotice{Title: "Wait a moment before you ask again.", Text: "The code we already sent can still arrive."}
	noticeLimit   = signInNotice{Title: "Too many codes were sent.", Text: "Please try again later."}
	noticeAddress = signInNotice{"That address isn’t complete.", "Type it like you@example.com.", "bad"}
)

type signInView struct {
	ReturnTo string
	Email    string
	Provider string
	Step     signInStep
	Notice   signInNotice
}

// Reason says what the person comes back to, when a link brought them here.
func (v signInView) Reason() string {
	path, _, _ := strings.Cut(v.ReturnTo, "?")
	switch {
	case strings.HasPrefix(path, "/claim/"):
		return "After this, you take over your agent’s account."
	case strings.HasPrefix(path, "/orp/approve/"):
		return "After this, you answer your agent’s request."
	case path == "/oauth/authorize", path == "/device":
		return "After this, you connect your agent."
	}
	return ""
}

func (v signInView) Night() bool { return v.Step != stepStart && v.Step != stepFailed }

func (v signInView) Minutes() int { return database.EmailCodeMinutes }

func (h *HostedHandler) signInPage(c *gin.Context, status int, view signInView) {
	if login := h.ownerLogin(); login != nil {
		view.Provider = login.Name()
	}
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Status(status)
	if err := signInTemplate.Execute(c.Writer, view); err != nil {
		c.Abort()
	}
}

var signInTemplate = template.Must(template.New("sign-in").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex">
<link rel="icon" type="image/svg+xml" href="/landing-v9/brand/favicon.svg">
<title>{{if .Night}}Enter your code{{else}}Sign in{{end}} · Allagio</title>
<style>
@font-face{font-family:Bricolage;src:url(/landing-v9/fonts/bricolage-grotesque.woff2) format('woff2');font-weight:200 800;font-display:swap}
@font-face{font-family:Hanken;src:url(/landing-v9/fonts/hanken-grotesk.woff2) format('woff2');font-weight:100 900;font-display:swap}
:root{--ink:#161a3f;--soft:#4a4f78;--line:#c3dbe6;--day:#e4f3f8;--sun:#ff6b2c;--gold:#ffcb45;--stop:#b3261e;--sky:#fde5bf;--water:#1c5a43;--display:Bricolage,sans-serif}
.night{--sky:#1a1f55;--water:#101a45}
*{box-sizing:border-box}
body{margin:0;background:#fff;color:var(--ink);font:500 19px/1.45 Hanken,sans-serif}
.page{display:grid;grid-template-columns:minmax(520px,41%) 1fr;min-height:100vh}
.side{display:flex;flex-direction:column;padding:22px max(5vw,20px) 26px}
main{flex:1;display:flex;flex-direction:column;justify-content:center;width:100%;max-width:440px;padding:32px 0}
.logo{display:inline-flex;align-items:center;align-self:start;gap:10px;min-height:46px;font:800 27px/1 var(--display);letter-spacing:-.03em;text-decoration:none}
h1{margin:0;font:800 72px/.96 var(--display);letter-spacing:-.05em;text-wrap:balance}
h1.long{font-size:66px}
p{margin:0}
a{color:inherit;text-underline-offset:5px}
.lead{margin:16px 0 28px;text-wrap:pretty}
.lead b{overflow-wrap:anywhere}
.reason,.notice{margin-bottom:22px;padding:15px 18px;border-radius:10px;font-size:18px;line-height:1.4}
.reason{background:var(--day);font-weight:600}
.notice{background:var(--gold)}
.notice b{display:block}
.good{background:var(--day)}
.bad{background:var(--stop);color:#fff}
label{display:block;margin-bottom:8px;font-size:18px;font-weight:600}
input{display:block;width:100%;height:58px;margin-bottom:12px;padding:0 18px;border:2px solid var(--ink);border-radius:10px;background:#fff;color:inherit;font:inherit}
input::placeholder{color:var(--soft);opacity:1}
#code{height:92px;padding:0 20px;font:800 60px/1 var(--display);letter-spacing:.36em;font-variant-numeric:tabular-nums}
#code::placeholder{color:var(--line)}
[aria-invalid]{border-color:var(--stop);box-shadow:inset 0 0 0 1px var(--stop)}
.go,.provider{display:flex;align-items:center;justify-content:center;gap:12px;width:100%;min-height:58px;padding:0 18px;border:0;border-radius:10px;color:inherit;font:700 19px/1.2 Hanken,sans-serif;text-align:center;text-decoration:none;cursor:pointer}
.go{background:var(--sun)}
.provider{box-shadow:inset 0 0 0 2px var(--ink)}
.provider:hover{background:var(--day)}
.or{display:flex;align-items:center;gap:14px;margin:20px 0 14px;color:var(--soft);font-size:17px;font-weight:600}
.or::before,.or::after{content:"";flex:1;height:2px;background:var(--line)}
.other{display:flex;flex-wrap:wrap;gap:4px 26px;margin-top:14px;font-size:18px;font-weight:600}
.other button,.other a{display:block;padding:11px 0;border:0;background:none;color:inherit;font:inherit;line-height:1.3;text-decoration:underline;text-underline-offset:5px;cursor:pointer}
.tip{margin-top:10px;color:var(--soft);font-size:17px;line-height:1.4}
footer{display:flex;gap:22px;font-size:16px;font-weight:600}
footer a{padding:10px 0}
:focus-visible{outline:3px solid var(--sun);outline-offset:3px;border-radius:10px}
.view{position:relative;overflow:hidden;background:var(--sky)}
.view svg{position:absolute;left:-96%;bottom:70px;width:196%;height:auto}
.view::after{content:"";position:absolute;inset:auto 0 0;height:116px;background:linear-gradient(transparent,var(--water) 46px)}
@media(max-width:820px){
.page{display:flex;flex-direction:column}
.side{flex:none;padding:14px 20px 12px}
main{max-width:none;padding:34px 0 18px}
h1{font-size:54px}
h1.long{font-size:50px}
.lead{margin:12px 0 24px;font-size:18px}
#code{height:80px;padding:0 16px;font-size:50px}
.view{flex:1;min-height:200px}
.view svg{left:-100%;bottom:26px;width:200%}
.view::after{height:72px}
}
</style>
</head>
<body>
<div class="page{{if .Night}} night{{end}}">
<div class="side">
<a class="logo" href="/"><svg width="36" height="36" viewBox="0 0 32 32" aria-hidden="true"><path d="M2.4 9.6C8.8 9.6 11.6 9.6 14.8 15.2M2.4 22.4C8.8 22.4 11.6 22.4 14.8 16.8M14.2 16H29.4" fill="none" stroke="currentColor" stroke-linecap="round" stroke-width="3.7"/><circle cx="17.2" cy="16" r="4.6" fill="var(--sun)"/></svg>Allagio</a>
<main>
{{if eq .Step "failed"}}
<h1 class="long">You’re not signed in yet</h1>
<p class="lead">{{.Notice.Text}}</p>
<a class="go" href="/auth/login?return_to={{.ReturnTo}}">Try again</a>
{{else if eq .Step "unsent"}}
<h1>The email didn’t go out</h1>
<p class="lead">We couldn’t send a code to <b>{{.Email}}</b>. Check the address, then try again.</p>
<form method="post" action="/auth/email">
<input type="hidden" name="return_to" value="{{.ReturnTo}}">
<input type="hidden" name="email" value="{{.Email}}">
<button class="go">Try again</button>
</form>
<div class="other"><a href="/auth/login?return_to={{.ReturnTo}}">Use another address</a></div>
{{else if eq .Step "renew"}}
<h1>Get a new code</h1>
<p class="lead">We’ll send it to <b>{{.Email}}</b>.</p>
{{template "notice" .Notice}}
<form method="post" action="/auth/email/again"><button class="go">Send a new code</button></form>
<div class="other"><a href="/auth/login?return_to={{.ReturnTo}}">Use another address</a></div>
{{else if .Night}}
{{if eq .Step "confirm"}}
<h1>Confirm it’s you</h1>
<p class="lead">{{if eq .Provider "Google"}}Google{{else}}Your sign-in service{{end}} can’t tell us that this address is yours, so we sent six digits to <b>{{.Email}}</b>. They work for {{.Minutes}} minutes.</p>
{{else}}
<h1>Check your email</h1>
<p class="lead">We sent six digits to <b>{{.Email}}</b>. They work for {{.Minutes}} minutes.</p>
{{end}}
{{template "notice" .Notice}}
<form method="post" action="/auth/email/verify">
<label for="code">Six-digit code</label>
<input id="code" name="code" placeholder="000000" inputmode="numeric" autocomplete="one-time-code" pattern="[0-9 ]*" maxlength="7" required autofocus{{if eq .Notice.Tone "bad"}} aria-invalid="true" aria-describedby="notice"{{end}}>
<button class="go">Continue</button>
</form>
<div class="other">
<form method="post" action="/auth/email/again"><button>Send a new code</button></form>
<a href="/auth/login?return_to={{.ReturnTo}}">Use another address</a>
</div>
<p class="tip">Type the code here only. Never give it to an agent.</p>
{{else}}
{{with .Reason}}<p class="reason">{{.}}</p>{{end}}
<h1>Sign in</h1>
<p class="lead">New here? Same page. Your account is made the first time you sign in.</p>
{{template "notice" .Notice}}
{{with .Provider}}<a class="provider" href="/auth/provider?return_to={{$.ReturnTo}}">{{if eq . "Google"}}<svg width="22" height="22" viewBox="0 0 48 48" aria-hidden="true"><path fill="#EA4335" d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z"/><path fill="#4285F4" d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z"/><path fill="#FBBC05" d="M10.53 28.59c-.48-1.45-.76-2.99-.76-4.59s.27-3.14.76-4.59l-7.98-6.19C.92 16.46 0 20.12 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z"/><path fill="#34A853" d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z"/></svg>{{end}}Continue with {{.}}</a>
<p class="or">or</p>{{end}}
<form method="post" action="/auth/email">
<input type="hidden" name="return_to" value="{{.ReturnTo}}">
<label for="email">Your email</label>
<input id="email" name="email" type="email" value="{{.Email}}" placeholder="you@example.com" autocomplete="email" maxlength="254" required{{if eq .Notice.Tone "bad"}} aria-invalid="true" aria-describedby="notice"{{end}}>
<button class="go">Email me a code</button>
</form>
{{end}}
</main>
<footer><a href="/terms">Terms</a><a href="/privacy">Privacy</a></footer>
</div>
<div class="view" aria-hidden="true">
<svg viewBox="0 0 2098 749" overflow="visible">
{{if .Night}}<g fill="#fff1d6"><circle cx="1130" cy="190" r="2.5"/><circle cx="1240" cy="40" r="2"/><circle cx="1530" cy="60" r="3"/><circle cx="1330" cy="280" r="2.5"/><circle cx="1800" cy="190" r="2"/><circle cx="1880" cy="110" r="3"/><circle cx="1990" cy="40" r="2.5"/></g><circle cx="1400" cy="140" r="46" fill="#ffeec2"/><image href="/landing-v9/canal/night.webp" width="2098" height="749"/>
{{else}}<circle cx="1176" cy="397" r="49" fill="#f0602c"/><image href="/landing-v9/canal/dusk.webp" width="2098" height="749"/>{{end}}
</svg>
</div>
</div>
</body>
</html>
{{define "notice"}}{{if .Title}}<p class="notice {{.Tone}}" id="notice" role="{{if eq .Tone "good"}}status{{else}}alert{{end}}"><b>{{.Title}}</b>{{.Text}}</p>{{end}}{{end}}
`))
