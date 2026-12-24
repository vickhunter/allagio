package handlers

import (
	"context"
	"net/url"

	"affilio-api/internal/database"
	"affilio-api/internal/preview"
	"affilio-api/internal/seedcatalog"

	"github.com/gin-gonic/gin"
)

func domainProof(ctx context.Context, fetch preview.Fetcher, host, token string) (proved, reachable bool, err error) {
	wellKnown, home, err := siteVerificationURLs(host)
	if err != nil {
		return false, false, err
	}
	if doc, fetchErr := fetch.FetchDocument(ctx, wellKnown); fetchErr == nil {
		if fileProves(doc, token) {
			return true, true, nil
		}
		reachable = true
	}
	if doc, fetchErr := fetch.FetchDocument(ctx, home); fetchErr == nil {
		return metaProves(doc, token), true, nil
	}
	return false, reachable, nil
}

func productHost(websiteURL string) (string, error) {
	parsed, err := url.Parse(websiteURL)
	if err != nil {
		return "", err
	}
	return canonicalVerificationHost(parsed.Host)
}

func (h *AssessmentsHandler) verifyProduct(ctx context.Context, product *database.Product) (bool, error) {
	if product.VerifiedAt == nil {
		host, err := productHost(product.WebsiteURL)
		if err != nil {
			return false, nil
		}
		proved, _, err := domainProof(ctx, h.Fetch, host, product.VerificationToken)
		if err != nil || !proved {
			return false, nil
		}
	}
	marked, err := h.DB.MarkProductVerified(ctx, product.ID, product.WebsiteURL)
	if err != nil || !marked {
		return false, err
	}
	listed, err := h.DB.ProductHasListedOffer(ctx, product.ID)
	if err != nil || !listed {
		return true, err
	}
	return true, claimSeedListings(ctx, h.DB, product.WebsiteURL)
}

func claimSeedListings(ctx context.Context, db *database.DB, claimURL string) error {
	return db.VerifySeedListings(ctx, claimURL, func(seedURL string) bool {
		return seedcatalog.SameClaim(claimURL, seedURL)
	})
}

func productVerificationJSON(product *database.Product, verified bool) gin.H {
	body := gin.H{"verified": verified}
	host, err := productHost(product.WebsiteURL)
	if verified || err != nil {
		return body
	}
	body["file_url"] = "https://" + host + "/.well-known/offer-rails.txt"
	body["file_body"] = product.VerificationToken
	body["meta_tag"] = `<meta name="offer-rails-verification" content="` + product.VerificationToken + `">`
	body["next_step"] = "Optional. Serve file_body at file_url, or put meta_tag in the head of the home page, then call run_assessment again. Until then the listing shows as unverified."
	return body
}
