package services

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"affilio-api/internal/database"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const googleIssuer = "https://accounts.google.com"

type OwnerLogin interface {
	Name() string
	AuthorizationURL(state, nonce, verifier string) string
	Verify(context.Context, string, string, string) (database.Owner, error)
}

type OIDCLogin struct {
	config   oauth2.Config
	verifier *oidc.IDTokenVerifier
	issuer   string
	client   *http.Client
}

func NewOIDCLogin(ctx context.Context, issuer, clientID, clientSecret, callbackURL string) (*OIDCLogin, error) {
	u, err := url.Parse(issuer)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || clientID == "" || clientSecret == "" {
		return nil, errors.New("OIDC requires an HTTPS issuer, client ID and client secret")
	}
	client := &http.Client{Timeout: 10 * time.Second}
	ctx = oidc.ClientContext(ctx, client)
	p, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, err
	}
	return &OIDCLogin{config: oauth2.Config{ClientID: clientID, ClientSecret: clientSecret, RedirectURL: callbackURL, Endpoint: p.Endpoint(), Scopes: []string{oidc.ScopeOpenID, "email", "profile"}}, verifier: p.Verifier(&oidc.Config{ClientID: clientID}), issuer: issuer, client: client}, nil
}

func (l *OIDCLogin) AuthorizationURL(state, nonce, verifier string) string {
	options := []oauth2.AuthCodeOption{oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)}
	if l.issuer == googleIssuer {
		options = append(options, oauth2.SetAuthURLParam("prompt", "select_account"))
	}
	return l.config.AuthCodeURL(state, options...)
}

func (l *OIDCLogin) Name() string {
	if l.issuer == googleIssuer {
		return "Google"
	}
	return "your sign-in service"
}

// googleProvesMailbox follows Google's rule for when it speaks for an address:
// a Gmail address, or a Workspace account. Any other address may have changed
// hands since Google checked it.
func googleProvesMailbox(email, workspace string) bool {
	return workspace != "" || strings.HasSuffix(strings.ToLower(email), "@gmail.com")
}

func (l *OIDCLogin) Verify(ctx context.Context, code, nonce, verifier string) (database.Owner, error) {
	ctx = oidc.ClientContext(ctx, l.client)
	token, err := l.config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return database.Owner{}, errors.New("sign-in exchange failed")
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return database.Owner{}, errors.New("sign-in did not return an identity token")
	}
	id, err := l.verifier.Verify(ctx, raw)
	if err != nil || id.Nonce != nonce || id.Subject == "" {
		return database.Owner{}, errors.New("invalid sign-in identity")
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
		Workspace     string `json:"hd"`
	}
	if err = id.Claims(&claims); err != nil || !claims.EmailVerified || len(claims.Email) > 255 || !strings.Contains(claims.Email, "@") || len(claims.Name) > 255 {
		return database.Owner{}, errors.New("a verified email is required")
	}
	return database.Owner{
		Issuer: l.issuer, Subject: id.Subject, Email: strings.ToLower(claims.Email), Name: claims.Name,
		MailboxProven: l.issuer == googleIssuer && googleProvesMailbox(claims.Email, claims.Workspace),
	}, nil
}
