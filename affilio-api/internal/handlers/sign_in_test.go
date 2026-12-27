package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"affilio-api/internal/database"
	"affilio-api/internal/services"

	"github.com/gin-gonic/gin"
)

type codeMailer struct {
	to, subject string
	fail, off   bool
}

func (m *codeMailer) Enabled() bool { return !m.off }
func (m *codeMailer) Send(_ context.Context, to, subject, _ string) error {
	if m.fail {
		return errors.New("smtp down")
	}
	m.to, m.subject = to, subject
	return nil
}

type signInBrowser struct {
	t       *testing.T
	h       *HostedHandler
	r       *gin.Engine
	mail    *codeMailer
	login   *fakeOwnerLogin
	cookies map[string]string
}

func newSignInBrowser(t *testing.T) *signInBrowser {
	t.Helper()
	db, cleanup := setupTestDB(t)
	t.Cleanup(cleanup)
	if _, err := db.Pool.Exec(context.Background(), `TRUNCATE owner_email_codes, owner_identities`); err != nil {
		t.Fatal(err)
	}
	h, r, _ := hostedTestServer(t, db)
	mail := &codeMailer{}
	h.Mail = mail
	return &signInBrowser{t: t, h: h, r: r, mail: mail, login: h.Login.(*fakeOwnerLogin), cookies: map[string]string{}}
}

func (b *signInBrowser) do(req *http.Request) *httptest.ResponseRecorder {
	b.t.Helper()
	for name, value := range b.cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	rec := httptest.NewRecorder()
	b.r.ServeHTTP(rec, req)
	for _, cookie := range rec.Result().Cookies() {
		b.cookies[cookie.Name] = cookie.Value
		if cookie.MaxAge < 0 {
			delete(b.cookies, cookie.Name)
		}
	}
	return rec
}

func (b *signInBrowser) get(path string) *httptest.ResponseRecorder {
	return b.do(httptest.NewRequest(http.MethodGet, path, nil))
}

func (b *signInBrowser) post(path string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", b.h.BaseURL)
	return b.do(req)
}

func (b *signInBrowser) want(rec *httptest.ResponseRecorder, status int, text string) {
	b.t.Helper()
	if rec.Code != status || !strings.Contains(rec.Body.String()+rec.Header().Get("Location"), text) {
		b.t.Fatalf("got %d %q %s, want %d %q", rec.Code, rec.Header().Get("Location"), rec.Body.String(), status, text)
	}
}

func (b *signInBrowser) askCode(email string) string {
	b.t.Helper()
	b.want(b.post("/auth/email", url.Values{"email": {email}, "return_to": {"/owner/deals"}}), http.StatusSeeOther, "/auth/email")
	return b.code()
}

func (b *signInBrowser) code() string {
	b.t.Helper()
	code := regexp.MustCompile(`^\d{6}`).FindString(b.mail.subject)
	if code == "" {
		b.t.Fatalf("no code in %q", b.mail.subject)
	}
	return code
}

func (b *signInBrowser) enter(code string) *httptest.ResponseRecorder {
	return b.post("/auth/email/verify", url.Values{"code": {code}})
}

func (b *signInBrowser) viaProvider(o database.Owner) *httptest.ResponseRecorder {
	b.t.Helper()
	b.login.owner = o
	start := b.get("/auth/provider?return_to=/owner/deals")
	target, err := url.Parse(start.Header().Get("Location"))
	if err != nil || start.Code != http.StatusFound {
		b.t.Fatalf("provider start: %d %v", start.Code, err)
	}
	return b.get("/auth/callback?code=valid-code&state=" + url.QueryEscape(target.Query().Get("state")))
}

func (b *signInBrowser) owner() *database.Owner {
	b.t.Helper()
	o, err := b.h.DB.OwnerSession(context.Background(), services.HashAPIKey(b.cookies[b.h.cookieName()]))
	if err != nil {
		b.t.Fatalf("not signed in: %v", err)
	}
	return o
}

func (b *signInBrowser) signOut() { b.cookies = map[string]string{} }

func (b *signInBrowser) laterThanAMinute() {
	b.t.Helper()
	if _, err := b.h.DB.Pool.Exec(context.Background(), `UPDATE owner_email_codes SET created_at=created_at-INTERVAL '2 minutes'`); err != nil {
		b.t.Fatal(err)
	}
}

func wrongCode(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

func TestSignInPageOffersBothWays(t *testing.T) {
	b := newSignInBrowser(t)
	page := b.get("/auth/login?return_to=/claim/abc")
	b.want(page, http.StatusOK, "Continue with Google")
	b.want(page, http.StatusOK, "take over your agent’s account")
	b.want(page, http.StatusOK, `value="/claim/abc"`)
	b.h.Login = nil
	if page = b.get("/auth/login"); strings.Contains(page.Body.String(), "Continue with") || !strings.Contains(page.Body.String(), "Email me a code") {
		t.Fatalf("page without a provider: %s", page.Body.String())
	}
	b.want(b.get("/auth/login?return_to=https://evil.example"), http.StatusBadRequest, "invalid return path")
}

func TestEmailCodeSignsInOnce(t *testing.T) {
	b := newSignInBrowser(t)
	code := b.askCode("New.Person@Example.com")
	if b.mail.to != "new.person@example.com" {
		t.Fatalf("sent to %q", b.mail.to)
	}
	b.want(b.get("/auth/email"), http.StatusOK, "new.person@example.com")
	b.want(b.enter(wrongCode(code)), http.StatusBadRequest, "isn’t right")
	state := b.cookies[b.h.codeCookieName()]
	b.want(b.enter(code[:3]+" "+code[3:]), http.StatusFound, "/owner/deals")
	first := b.owner()
	if first.Email != "new.person@example.com" || first.Name != "new.person" {
		t.Fatalf("owner: %+v", first)
	}

	b.signOut()
	b.cookies[b.h.codeCookieName()] = state
	b.want(b.enter(code), http.StatusSeeOther, "/auth/login")

	b.laterThanAMinute()
	b.want(b.enter(b.askCode("new.person@example.com")), http.StatusFound, "/owner/deals")
	if again := b.owner(); again.ID != first.ID {
		t.Fatalf("a second sign-in opened %s, not %s", again.ID, first.ID)
	}
}

func TestEmailCodeStopsGuessing(t *testing.T) {
	b := newSignInBrowser(t)
	code := b.askCode("person@example.com")
	for range database.EmailCodeTries {
		b.want(b.enter(wrongCode(code)), http.StatusBadRequest, "isn’t right")
	}
	b.want(b.enter(code), http.StatusBadRequest, "no longer works")

	other := &signInBrowser{t: t, h: b.h, r: b.r, mail: b.mail, login: b.login, cookies: map[string]string{}}
	b.laterThanAMinute()
	code = b.askCode("person@example.com")
	b.want(other.enter(code), http.StatusSeeOther, "/auth/login")

	if _, err := b.h.DB.Pool.Exec(context.Background(), `UPDATE owner_email_codes SET expires_at=NOW()`); err != nil {
		t.Fatal(err)
	}
	b.want(b.enter(code), http.StatusBadRequest, "no longer works")
}

func TestEmailCodeLimits(t *testing.T) {
	b := newSignInBrowser(t)
	form := url.Values{"email": {"person@example.com"}, "return_to": {"/owner"}}
	b.askCode("person@example.com")
	b.want(b.post("/auth/email/again", nil), http.StatusTooManyRequests, "Wait a moment")
	b.want(b.post("/auth/email/again", nil), http.StatusTooManyRequests, "Check your email")
	for range 4 {
		b.laterThanAMinute()
		b.want(b.post("/auth/email/again", nil), http.StatusSeeOther, "/auth/email?sent=again")
	}
	b.want(b.get("/auth/email?sent=again"), http.StatusOK, "A new code is on its way")
	b.laterThanAMinute()
	b.want(b.post("/auth/email", form), http.StatusTooManyRequests, "Too many codes")

	b.mail.fail = true
	b.want(b.post("/auth/email", url.Values{"email": {"other@example.com"}, "return_to": {"/owner"}}), http.StatusBadGateway, "couldn’t send")
	b.mail.fail = false
	b.askCode("other@example.com")

	b.want(b.post("/auth/email", url.Values{"email": {"Name <a@example.com>"}, "return_to": {"/owner"}}), http.StatusBadRequest, "isn’t complete")
	b.want(b.post("/auth/email", url.Values{"email": {"a@example.com"}, "return_to": {"//evil.example"}}), http.StatusBadRequest, "invalid return path")
	foreign := httptest.NewRequest(http.MethodPost, "/auth/email", strings.NewReader(form.Encode()))
	foreign.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	foreign.Header.Set("Origin", "https://evil.example")
	b.want(b.do(foreign), http.StatusForbidden, "this site")
}

func TestOneVisitorCannotUseUpEveryCode(t *testing.T) {
	b := newSignInBrowser(t)
	b.h.CodeLimiter = NewIPRateLimiter(2, time.Hour)
	b.askCode("one@example.com")
	b.askCode("two@example.com")
	b.want(b.post("/auth/email", url.Values{"email": {"three@example.com"}, "return_to": {"/owner"}}), http.StatusTooManyRequests, "Too many codes")
}

func TestAccountsFromTheOldSignInKeepWorking(t *testing.T) {
	b := newSignInBrowser(t)
	old, _ := testOwnerSession(t, b.h, "old-passkey", "Person@Gmail.com")

	b.want(b.viaProvider(database.Owner{Issuer: "https://accounts.google.com", Subject: "g-1", Email: "person@gmail.com", Name: "Person", MailboxProven: true}), http.StatusFound, "/owner/deals")
	if got := b.owner(); got.ID != old.ID {
		t.Fatalf("Google opened %s, not the old account %s", got.ID, old.ID)
	}
	b.signOut()
	b.want(b.enter(b.askCode("person@gmail.com")), http.StatusFound, "/owner/deals")
	if got := b.owner(); got.ID != old.ID {
		t.Fatalf("a code opened %s, not the old account %s", got.ID, old.ID)
	}
	b.signOut()
	b.laterThanAMinute()
	b.want(b.viaProvider(database.Owner{Issuer: "https://identity.example", Subject: "old-passkey", Email: "person@gmail.com"}), http.StatusSeeOther, "/auth/email")
	b.want(b.enter(b.code()), http.StatusFound, "/owner/deals")
	if got := b.owner(); got.ID != old.ID {
		t.Fatalf("the old sign-in opened %s, not %s", got.ID, old.ID)
	}
}

func TestAnUnprovenAccountIsNotSharedWithTheMailboxOwner(t *testing.T) {
	b := newSignInBrowser(t)
	stranger := database.Owner{Issuer: "https://accounts.google.com", Subject: "stranger", Email: "person@company.example"}
	b.mail.off = true
	b.want(b.viaProvider(stranger), http.StatusFound, "/owner/deals")
	session := b.cookies[b.h.cookieName()]
	b.mail.off = false

	b.signOut()
	b.want(b.enter(b.askCode("person@company.example")), http.StatusFound, "/owner/deals")
	if _, err := b.h.DB.OwnerSession(context.Background(), services.HashAPIKey(session)); err == nil {
		t.Fatal("the stranger is still signed in")
	}
	b.signOut()
	b.laterThanAMinute()
	b.want(b.viaProvider(stranger), http.StatusSeeOther, "/auth/email")
}

func TestAnOldAccountFollowsItsNewAddress(t *testing.T) {
	b := newSignInBrowser(t)
	old, _ := testOwnerSession(t, b.h, "old-passkey", "old@company.example")
	b.want(b.viaProvider(database.Owner{Issuer: "https://identity.example", Subject: "old-passkey", Email: "new@company.example"}), http.StatusSeeOther, "/auth/email")
	b.want(b.enter(b.code()), http.StatusFound, "/owner/deals")
	if got := b.owner(); got.ID != old.ID || got.Email != "new@company.example" {
		t.Fatalf("opened %+v, not %s", got, old.ID)
	}
}

func TestAnAddressGoogleCannotVouchForNeedsACode(t *testing.T) {
	b := newSignInBrowser(t)
	old, _ := testOwnerSession(t, b.h, "old-passkey", "person@company.example")
	google := database.Owner{Issuer: "https://accounts.google.com", Subject: "g-2", Email: "person@company.example", Name: "Person"}

	b.want(b.viaProvider(google), http.StatusSeeOther, "/auth/email")
	if b.cookies[b.h.cookieName()] != "" {
		t.Fatal("signed in without the code")
	}
	b.want(b.get("/auth/email"), http.StatusOK, "Confirm it’s you")
	b.want(b.enter(b.code()), http.StatusFound, "/owner/deals")
	if got := b.owner(); got.ID != old.ID {
		t.Fatalf("opened %s, not %s", got.ID, old.ID)
	}

	b.signOut()
	google.Email = "changed@company.example"
	b.want(b.viaProvider(google), http.StatusFound, "/owner/deals")
	if got := b.owner(); got.ID != old.ID || got.Email != "person@company.example" {
		t.Fatalf("the second Google sign-in opened %+v", got)
	}
}

func TestAnAgentsAddressIsNotAnAccount(t *testing.T) {
	b := newSignInBrowser(t)
	ctx := context.Background()
	for _, issuer := range []string{"https://offer-rails.agent", "orp-federated", "claimed:x"} {
		if _, err := b.h.DB.Pool.Exec(ctx, `INSERT INTO owners(issuer,subject,email,name,agent_only,human_login) VALUES($1,'s','person@example.com','Agent',true,true)`, issuer); err != nil {
			t.Fatal(err)
		}
	}
	b.want(b.enter(b.askCode("person@example.com")), http.StatusFound, "/owner/deals")
	if got := b.owner(); got.Issuer != database.EmailIssuer {
		t.Fatalf("signed in to %+v", got)
	}
}

func TestSignInFollowsAClaimedAgent(t *testing.T) {
	f := setupPermissions(t)
	ctx := context.Background()
	person := database.Owner{Issuer: database.EmailIssuer, Subject: "claimer@example.com", Email: "claimer@example.com", MailboxProven: true, Link: database.Identity{Issuer: "https://accounts.google.com", Subject: "g-3"}}
	if _, err := f.db.StartOwnerSession(ctx, person, "before", "csrf"); err != nil {
		t.Fatal(err)
	}
	head, err := f.db.OwnerSession(ctx, "before")
	if err != nil {
		t.Fatal(err)
	}
	agent := joinDefault(t, f.r)
	code := mintClaim(t, f.r, agent.token)
	if _, problem, err := f.db.ClaimParty(ctx, services.HashAPIKey(code), head.ID, "claimed", "csrf", time.Now()); err != nil || problem != "" {
		t.Fatalf("claim: %q %v", problem, err)
	}
	for i, id := range []database.Identity{{Issuer: person.Issuer, Subject: person.Subject}, person.Link} {
		token := "after" + string(rune('a'+i))
		if _, err = f.db.StartOwnerSession(ctx, database.Owner{Issuer: id.Issuer, Subject: id.Subject}, token, "csrf"); err != nil {
			t.Fatal(err)
		}
		if got, err := f.db.OwnerSession(ctx, token); err != nil || got.ID != agent.owner {
			t.Fatalf("%s opened %+v %v", id.Issuer, got, err)
		}
	}
}

func TestProviderFailureReturnsToTheSignInPage(t *testing.T) {
	b := newSignInBrowser(t)
	start := b.get("/auth/provider?return_to=/claim/abc")
	target, _ := url.Parse(start.Header().Get("Location"))
	rec := b.get("/auth/callback?error=access_denied&state=" + url.QueryEscape(target.Query().Get("state")))
	b.want(rec, http.StatusBadRequest, "not signed in yet")
	b.want(rec, http.StatusBadRequest, `return_to=%2fclaim%2fabc`)
	b.want(b.get("/auth/callback?code=x&state=y"), http.StatusBadRequest, "not signed in yet")
}
