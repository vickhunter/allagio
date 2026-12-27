package handlers

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"net/mail"
	"strings"

	"affilio-api/internal/database"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
)

func (h *HostedHandler) codesOn() bool { return h.Mail != nil && h.Mail.Enabled() }

func (h *HostedHandler) codeCookieName() string {
	if h.secure() {
		return "__Host-dtr_code"
	}
	return "dtr_code"
}

func (h *HostedHandler) sameOriginForm(c *gin.Context) {
	if h.limited(c) {
		return
	}
	if !h.codesOn() {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32768)
	if c.GetHeader("Origin") != h.BaseURL || c.Request.ParseForm() != nil {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "open sign-in from this site"})
	}
}

// signInReturn is the checked path a person goes back to after signing in.
func signInReturn(c *gin.Context) (string, bool) {
	returnTo := c.DefaultQuery("return_to", "/owner")
	u, ok := loginReturnPathAllowed(returnTo)
	if ok && deviceSignInReturn(u) {
		returnTo = deviceReturnPath(u.Query().Get("user_code"))
	} else if ok {
		returnTo = mergeAttributionSource(returnTo, c.Query("source"))
		returnTo = mergeDemoReferral(returnTo, c.Query("ref"), c.Query("via"))
	}
	if !ok || len(returnTo) > 8192 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid return path"})
		return "", false
	}
	return returnTo, true
}

func (h *HostedHandler) LoginStart(c *gin.Context) {
	if h.limited(c) {
		return
	}
	returnTo, ok := signInReturn(c)
	if !ok {
		return
	}
	if h.codesOn() {
		h.signInPage(c, http.StatusOK, signInView{ReturnTo: returnTo})
		return
	}
	h.startProvider(c, returnTo)
}

func (h *HostedHandler) ProviderStart(c *gin.Context) {
	if h.limited(c) {
		return
	}
	if returnTo, ok := signInReturn(c); ok {
		h.startProvider(c, returnTo)
	}
}

func (h *HostedHandler) startProvider(c *gin.Context, returnTo string) {
	login := h.ownerLogin()
	if login == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "sign-in is starting"})
		return
	}
	var tokens [3]string
	for i := range tokens {
		var err error
		if tokens[i], err = randomToken(); err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
	}
	state, nonce, verifier := tokens[0], tokens[1], tokens[2]
	if err := h.DB.SaveLoginAttempt(c.Request.Context(), services.HashAPIKey(state), database.LoginAttempt{Nonce: nonce, Verifier: verifier, ReturnTo: returnTo}); err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	h.cookie(c, h.loginCookieName(), state, 600)
	c.Redirect(http.StatusFound, login.AuthorizationURL(state, nonce, verifier))
}

// signInFailed answers a provider sign-in that cannot finish.
func (h *HostedHandler) signInFailed(c *gin.Context, status int, returnTo, reason string) {
	if h.codesOn() {
		h.signInPage(c, status, signInView{ReturnTo: returnTo, Step: stepFailed})
		return
	}
	c.JSON(status, gin.H{"error": reason})
}

func (h *HostedHandler) LoginCallback(c *gin.Context) {
	if h.limited(c) {
		return
	}
	// Discovery can still be running. Leave the login cookie and the stored
	// attempt in place so the browser can retry this same callback.
	login := h.ownerLogin()
	if login == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "sign-in is starting"})
		return
	}
	ctx, state := c.Request.Context(), c.Query("state")
	cookie, err := c.Cookie(h.loginCookieName())
	h.cookie(c, h.loginCookieName(), "", -1)
	if err != nil || state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(cookie)) != 1 {
		h.signInFailed(c, http.StatusBadRequest, "/owner", "sign-in state mismatch")
		return
	}
	attempt, err := h.DB.ConsumeLoginAttempt(ctx, services.HashAPIKey(state))
	if err != nil {
		h.signInFailed(c, http.StatusBadRequest, "/owner", "sign-in attempt expired")
		return
	}
	if c.Query("code") == "" {
		h.signInFailed(c, http.StatusBadRequest, attempt.ReturnTo, "sign-in was cancelled")
		return
	}
	o, err := login.Verify(ctx, c.Query("code"), attempt.Nonce, attempt.Verifier)
	if err != nil {
		h.signInFailed(c, http.StatusUnauthorized, attempt.ReturnTo, "sign-in identity could not be verified")
		return
	}
	if h.codesOn() && !o.MailboxProven {
		identity := database.Identity{Issuer: o.Issuer, Subject: o.Subject}
		known, err := h.DB.KnownIdentity(ctx, identity)
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		if !known {
			h.sendCode(c, database.EmailCode{Email: o.Email, ReturnTo: attempt.ReturnTo, Link: identity, Name: o.Name}, "/auth/email")
			return
		}
		o.Email = ""
	}
	h.finishSignIn(c, o, attempt.ReturnTo)
}

func (h *HostedHandler) finishSignIn(c *gin.Context, o database.Owner, returnTo string) {
	token, err := randomToken()
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	csrf, err := randomToken()
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	o.Source = attributionSourceFromReturn(returnTo)
	created, err := h.DB.StartOwnerSession(c.Request.Context(), o, services.HashAPIKey(token), csrf)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	h.recordOwnerSignup(c, created)
	h.cookie(c, h.cookieName(), token, 8*3600)
	c.Redirect(http.StatusFound, returnTo)
}

func (h *HostedHandler) SendEmailCode(c *gin.Context) {
	returnTo := c.PostForm("return_to")
	if _, ok := loginReturnPathAllowed(returnTo); !ok || len(returnTo) > 8192 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid return path"})
		return
	}
	typed := strings.TrimSpace(c.PostForm("email"))
	address, err := mail.ParseAddress(typed)
	if err != nil || address.Address != typed || len(typed) > 254 || strings.ContainsAny(typed, "\r\n") {
		h.signInPage(c, http.StatusBadRequest, signInView{ReturnTo: returnTo, Email: typed, Notice: noticeAddress})
		return
	}
	h.sendCode(c, database.EmailCode{Email: strings.ToLower(typed), ReturnTo: returnTo}, "/auth/email")
}

func (h *HostedHandler) ResendEmailCode(c *gin.Context) {
	if pending, _, ok := h.pendingCode(c); ok {
		h.sendCode(c, pending, "/auth/email?sent=again")
	}
}

// pendingCode is the sign-in this browser started. Without one the person
// starts again.
func (h *HostedHandler) pendingCode(c *gin.Context) (database.EmailCode, string, bool) {
	state, err := c.Cookie(h.codeCookieName())
	if err == nil {
		var pending database.EmailCode
		if pending, err = h.DB.PendingEmailCode(c.Request.Context(), services.HashAPIKey(state)); err == nil {
			return pending, state, true
		}
	}
	c.Redirect(http.StatusSeeOther, "/auth/login")
	return database.EmailCode{}, "", false
}

func (h *HostedHandler) sendCode(c *gin.Context, e database.EmailCode, next string) {
	if !h.CodeLimiter.Allow(h.eventClientIP(c)) {
		h.codeRefused(c, e, noticeLimit)
		return
	}
	state, err := randomToken()
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	code := fmt.Sprintf("%06d", n)
	err = h.DB.SaveEmailCode(c.Request.Context(), services.HashAPIKey(state), codeHash(state, code), e)
	switch {
	case errors.Is(err, database.ErrEmailCodeWait):
		h.codeRefused(c, e, noticeWait)
		return
	case errors.Is(err, database.ErrEmailCodeLimit):
		h.codeRefused(c, e, noticeLimit)
		return
	case err != nil:
		c.Status(http.StatusInternalServerError)
		return
	}
	body := fmt.Sprintf("Your Allagio code is %s\n\nEnter it on the page where you are signing in. It works once, for %d minutes.\n\nIf you didn’t ask for it, ignore this email. Never give the code to anyone, your agent included.\n", code, database.EmailCodeMinutes)
	if err = h.Mail.Send(c.Request.Context(), e.Email, code+" is your Allagio code", body); err != nil {
		log.Printf("sign-in code could not be sent: %v", err)
		_ = h.DB.ForgetEmailCode(c.Request.Context(), services.HashAPIKey(state))
		h.signInPage(c, http.StatusBadGateway, signInView{ReturnTo: e.ReturnTo, Email: e.Email, Step: stepUnsent})
		return
	}
	h.cookie(c, h.codeCookieName(), state, 3600)
	c.Redirect(http.StatusSeeOther, next)
}

// codeRefused stays on the code page when this browser already has a code for
// the same address.
func (h *HostedHandler) codeRefused(c *gin.Context, e database.EmailCode, notice signInNotice) {
	view := signInView{ReturnTo: e.ReturnTo, Email: e.Email, Notice: notice}
	if state, err := c.Cookie(h.codeCookieName()); err == nil {
		pending, err := h.DB.PendingEmailCode(c.Request.Context(), services.HashAPIKey(state))
		if err == nil && pending == e {
			view.Step = codeView(e).Step
		}
	}
	h.signInPage(c, http.StatusTooManyRequests, view)
}

func codeView(e database.EmailCode) signInView {
	view := signInView{ReturnTo: e.ReturnTo, Email: e.Email, Step: stepCode}
	if e.Link != (database.Identity{}) {
		view.Step = stepConfirm
	}
	return view
}

func codeHash(state, code string) string { return services.HashAPIKey(state + ":" + code) }

func (h *HostedHandler) EmailCodePage(c *gin.Context) {
	if h.limited(c) {
		return
	}
	if pending, _, ok := h.pendingCode(c); ok {
		view := codeView(pending)
		if c.Query("sent") == "again" {
			view.Notice = noticeSent
		}
		h.signInPage(c, http.StatusOK, view)
	}
}

func (h *HostedHandler) VerifyEmailCode(c *gin.Context) {
	pending, state, ok := h.pendingCode(c)
	if !ok {
		return
	}
	code := strings.Join(strings.Fields(c.PostForm("code")), "")
	used, err := h.DB.UseEmailCode(c.Request.Context(), services.HashAPIKey(state), codeHash(state, code))
	view := codeView(pending)
	switch {
	case errors.Is(err, database.ErrEmailCodeWrong):
		view.Notice = noticeWrong
	case errors.Is(err, database.ErrEmailCodeExpired):
		view.Notice, view.Step = noticeExpired, stepRenew
	case err != nil:
		c.Status(http.StatusInternalServerError)
		return
	}
	if err != nil {
		h.signInPage(c, http.StatusBadRequest, view)
		return
	}
	h.cookie(c, h.codeCookieName(), "", -1)
	o := database.Owner{Issuer: database.EmailIssuer, Subject: used.Email, Email: used.Email, Name: used.Name, MailboxProven: true, Link: used.Link}
	h.finishSignIn(c, o, used.ReturnTo)
}
