package database

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrClickNotFound          = errors.New("click not found")
	ErrConversionNotFound     = errors.New("conversion not found")
	ErrRefundCurrencyMismatch = errors.New("refund currency does not match the sale")
	ErrOfferNotFound          = errors.New("offer not found")
)

type MarketplaceOffer struct {
	BuyerFields
	PricingURL         string
	OfferID            string
	ProductName        string
	ProductTagline     string
	WebsiteURL         string
	PrimaryCategory    string
	Keywords           []string
	Tags               []string
	CommissionType     string
	CommissionValue    float64
	CommissionCurrency string
	CookieDurationDays int
	RefundWindowDays   int
	Terms              string
	ProgramID          *string
	TrackingCode       *string
	CampaignStatus     *string
	ListingTrust       string
	SourceURL          string
	CommissionText     string
	CommissionSource   string
	LastChecked        *time.Time
	ApplyURL           string
	PlacementScope     string
	Category           string
	MakerName          string
	PlacementHistory   *PlacementHistory
}

const offerBuyerColumns = `p.buyer_summary, p.audience_tags, p.buyer_terms_url, p.pricing_kind, p.pricing_amount_minor,
       p.pricing_currency, p.pricing_billing_period, p.pricing_source_url, p.pricing_checked_at, COALESCE(p.pricing_url,'')`

func (m *MarketplaceOffer) scanOffer(row interface{ Scan(...any) error }, withCampaign bool) error {
	fields := []any{&m.OfferID, &m.ProductName, &m.ProductTagline, &m.WebsiteURL, &m.PrimaryCategory,
		&m.Keywords, &m.Tags, &m.CommissionType, &m.CommissionValue, &m.CommissionCurrency,
		&m.CookieDurationDays, &m.RefundWindowDays, &m.Terms, &m.ProgramID}
	if withCampaign {
		fields = append(fields, &m.TrackingCode, &m.CampaignStatus)
	}
	fields = append(fields, &m.ListingTrust, &m.SourceURL, &m.CommissionText, &m.CommissionSource,
		&m.LastChecked, &m.ApplyURL, &m.PlacementScope, &m.Category, &m.MakerName)
	fields = append(fields, m.scanDestinations()...)
	return row.Scan(append(fields, &m.PricingURL)...)
}

func (d *DB) ListMarketplaceOffers(ctx context.Context, siteID string) ([]MarketplaceOffer, error) {
	return d.SearchMarketplaceOffers(ctx, siteID, "", "", "")
}

func (d *DB) SearchMarketplaceOffers(ctx context.Context, siteID, query, trust, category string) ([]MarketplaceOffer, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT o.id, p.name, COALESCE(p.tagline,''), p.website_url, COALESCE(p.primary_category,''),
       COALESCE(p.keywords,'{}'), COALESCE(p.tags,'{}'),
       o.commission_type, o.commission_value, o.commission_currency,
       o.cookie_duration_days, o.refund_window_days, COALESCE(o.terms,''),
       o.program_id, c.tracking_code, c.status,
       o.listing_trust, COALESCE(o.source_url,''), COALESCE(o.commission_text,''), COALESCE(o.commission_source,''),
       o.last_checked, COALESCE(o.apply_url,''), COALESCE(o.placement_scope,''), COALESCE(o.category,''),
       COALESCE(m.name,''), `+offerBuyerColumns+`
FROM offers o
JOIN products p ON p.id = o.product_id
LEFT JOIN makers m ON m.id = p.maker_id
LEFT JOIN campaigns c ON c.offer_id = o.id AND c.site_id = $1
WHERE o.status='listed'
  AND ($2 = '' OR o.listing_trust = $2)
  AND ($4 = '' OR o.category = $4)
  AND ($3 = '' OR p.name ILIKE $3 ESCAPE '\'
       OR COALESCE(p.tagline,'') ILIKE $3 ESCAPE '\'
       OR COALESCE(p.primary_category,'') ILIKE $3 ESCAPE '\'
       OR COALESCE(o.commission_text,'') ILIKE $3 ESCAPE '\'
       OR COALESCE(o.terms,'') ILIKE $3 ESCAPE '\'
       OR COALESCE(m.name,'') ILIKE $3 ESCAPE '\'
       OR EXISTS (SELECT 1 FROM unnest(COALESCE(p.keywords, '{}')) kw WHERE kw ILIKE $3 ESCAPE '\'))
ORDER BY CASE o.listing_trust WHEN 'verified' THEN 0 WHEN 'joined' THEN 1 ELSE 2 END,
         COALESCE(o.category, ''),
         CASE WHEN lower(btrim(COALESCE(o.commission_text, ''))) = 'terms on application' THEN 1 ELSE 0 END,
         o.last_checked DESC NULLS LAST,
         o.created_at DESC`, siteID, trust, likePattern(query), category)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MarketplaceOffer{}
	for rows.Next() {
		var m MarketplaceOffer
		if err := m.scanOffer(rows, true); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// PublicOfferCursor is the last row of a public offer page. Date is
// YYYY-MM-DD, or empty when last_checked is null (those rows sort last).
// Rank is 0 verified, 1 a maker's own unproved listing, 2 joined, 3 public
// program information, so owners' offers come before collected programs.
// Category is the row's taxonomy slug. Terms is 1 when commission_text is "terms on application" and 0
// otherwise, so quoted terms sort first inside a trust tier and category.
// ID is the offer id, ascending.
type PublicOfferCursor struct {
	Rank     int
	Category string
	Terms    int
	Date     string
	ID       string
}

type PublicOfferFilters struct {
	Query, Trust, Category string
	Audience, Currency     string
	PriceMaxMinor          *int64
}

const offerShelfRank = `(CASE WHEN o.listing_trust = 'verified' THEN 0
  WHEN o.listing_trust = 'joined' THEN 2
  WHEN COALESCE(o.source_url, '') = '' THEN 1 ELSE 3 END)`

// Collected reports whether Allagio listed this program itself from public
// information, and its owner has not claimed it.
func (m MarketplaceOffer) Collected() bool {
	return m.ShelfRank() > 1
}

// ShelfRank is the offer's place in the public feed, as offerShelfRank sorts it.
func (m MarketplaceOffer) ShelfRank() int {
	switch {
	case m.ListingTrust == "verified":
		return 0
	case m.ListingTrust == "joined":
		return 2
	case m.SourceURL == "":
		return 1
	default:
		return 3
	}
}

// ListPublicOffers returns the listed offers for the public feed: the same
// offer terms a publisher sees, minus site-scoped fields (ranking, tracking).
func (d *DB) ListPublicOffers(ctx context.Context, limit int) ([]MarketplaceOffer, error) {
	return d.SearchPublicOffers(ctx, limit, PublicOfferFilters{}, nil)
}

func (d *DB) SearchPublicOffers(ctx context.Context, limit int, filters PublicOfferFilters, after *PublicOfferCursor) ([]MarketplaceOffer, error) {
	return d.searchPublicOffers(ctx, limit, filters, after, nil)
}

func (d *DB) SearchRelatedPublicOffers(ctx context.Context, limit int, filters PublicOfferFilters, categories []string) ([]MarketplaceOffer, error) {
	if len(categories) == 0 {
		return nil, nil
	}
	filters.Category = ""
	return d.searchPublicOffers(ctx, limit, filters, nil, categories)
}

func (d *DB) searchPublicOffers(ctx context.Context, limit int, filters PublicOfferFilters, after *PublicOfferCursor, relatedCategories []string) ([]MarketplaceOffer, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 101 {
		limit = 101
	}
	var has bool
	var rank int
	var rowCategory string
	var terms int
	var date string
	var id any
	if after != nil {
		has = true
		rank = after.Rank
		rowCategory = after.Category
		terms = after.Terms
		date = after.Date
		id = after.ID
	}
	rows, err := d.Pool.Query(ctx, `
SELECT o.id, p.name, COALESCE(p.tagline,''), p.website_url, COALESCE(p.primary_category,''),
       COALESCE(p.keywords,'{}'), COALESCE(p.tags,'{}'),
       o.commission_type, o.commission_value, o.commission_currency,
       o.cookie_duration_days, o.refund_window_days, COALESCE(o.terms,''),
       o.program_id,
       o.listing_trust, COALESCE(o.source_url,''), COALESCE(o.commission_text,''), COALESCE(o.commission_source,''),
       o.last_checked, COALESCE(o.apply_url,''), COALESCE(o.placement_scope,''), COALESCE(o.category,''),
       COALESCE(m.name,''), `+offerBuyerColumns+`
FROM offers o
JOIN products p ON p.id = o.product_id
LEFT JOIN makers m ON m.id = p.maker_id
WHERE o.status='listed'
  AND ($2 = '' OR o.listing_trust = $2)
  AND ($8 = '' OR o.category = $8)
  AND ($11 = '' OR EXISTS (SELECT 1 FROM unnest(p.audience_tags) tag WHERE lower(tag) = lower($11)))
  AND ($12::bigint IS NULL OR p.pricing_kind = 'free'
       OR (p.pricing_kind IN ('fixed', 'from') AND p.pricing_currency = $13 AND p.pricing_amount_minor <= $12))
  AND ($14::text[] IS NULL OR o.category = ANY($14))
  AND ($3 = '' OR ($14::text[] IS NULL) = (p.name ILIKE $3 ESCAPE '\'
       OR COALESCE(p.tagline,'') ILIKE $3 ESCAPE '\'
       OR COALESCE(p.primary_category,'') ILIKE $3 ESCAPE '\'
       OR COALESCE(o.commission_text,'') ILIKE $3 ESCAPE '\'
       OR COALESCE(o.terms,'') ILIKE $3 ESCAPE '\'
       OR COALESCE(m.name,'') ILIKE $3 ESCAPE '\'
       OR EXISTS (SELECT 1 FROM unnest(COALESCE(p.keywords, '{}')) kw WHERE kw ILIKE $3 ESCAPE '\')))
  AND (
    NOT $4::bool
    OR `+offerShelfRank+` > $5
    OR (
      `+offerShelfRank+` = $5
      AND COALESCE(o.category, '') > $9
    )
    OR (
      `+offerShelfRank+` = $5
      AND COALESCE(o.category, '') = $9
      AND (CASE WHEN lower(btrim(COALESCE(o.commission_text, ''))) = 'terms on application' THEN 1 ELSE 0 END) > $10
    )
    OR (
      `+offerShelfRank+` = $5
      AND COALESCE(o.category, '') = $9
      AND (CASE WHEN lower(btrim(COALESCE(o.commission_text, ''))) = 'terms on application' THEN 1 ELSE 0 END) = $10
      AND (
        COALESCE(o.last_checked, DATE '-infinity') < COALESCE(NULLIF($6::text, '')::date, DATE '-infinity')
        OR (
          COALESCE(o.last_checked, DATE '-infinity') = COALESCE(NULLIF($6::text, '')::date, DATE '-infinity')
          AND o.id > $7::uuid
        )
      )
    )
  )
ORDER BY `+offerShelfRank+`,
         COALESCE(o.category, ''),
         CASE WHEN lower(btrim(COALESCE(o.commission_text, ''))) = 'terms on application' THEN 1 ELSE 0 END,
         o.last_checked DESC NULLS LAST,
         o.id ASC
LIMIT $1`, limit, filters.Trust, likePattern(filters.Query), has, rank, date, id, filters.Category, rowCategory, terms,
		filters.Audience, filters.PriceMaxMinor, filters.Currency, relatedCategories)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MarketplaceOffer{}
	for rows.Next() {
		var m MarketplaceOffer
		if err := m.scanOffer(rows, false); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	offerIDs := make([]string, 0, len(out))
	for _, offer := range out {
		offerIDs = append(offerIDs, offer.OfferID)
	}
	histories, err := d.PublicPlacementHistory(ctx, offerIDs, nil, time.Now())
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].PlacementHistory = histories[out[i].OfferID]
	}
	return out, nil
}

// GetPublicOffer returns one listed offer for the public offer page.
func (d *DB) GetPublicOffer(ctx context.Context, id string) (MarketplaceOffer, error) {
	var m MarketplaceOffer
	row := d.Pool.QueryRow(ctx, `
SELECT o.id, p.name, COALESCE(p.tagline,''), p.website_url, COALESCE(p.primary_category,''),
       COALESCE(p.keywords,'{}'), COALESCE(p.tags,'{}'),
       o.commission_type, o.commission_value, o.commission_currency,
       o.cookie_duration_days, o.refund_window_days, COALESCE(o.terms,''),
       o.program_id,
       o.listing_trust, COALESCE(o.source_url,''), COALESCE(o.commission_text,''), COALESCE(o.commission_source,''),
       o.last_checked, COALESCE(o.apply_url,''), COALESCE(o.placement_scope,''), COALESCE(o.category,''),
       COALESCE(m.name,''), `+offerBuyerColumns+`
FROM offers o
JOIN products p ON p.id = o.product_id
LEFT JOIN makers m ON m.id = p.maker_id
WHERE o.id = $1 AND o.status = 'listed'`, id)
	err := m.scanOffer(row, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return MarketplaceOffer{}, ErrOfferNotFound
	}
	if err != nil {
		return MarketplaceOffer{}, err
	}
	histories, err := d.PublicPlacementHistory(ctx, []string{m.OfferID}, nil, time.Now())
	m.PlacementHistory = histories[m.OfferID]
	return m, err
}

func likePattern(q string) string {
	q = strings.TrimSpace(q)
	if q == "" {
		return ""
	}
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + replacer.Replace(q) + "%"
}

// JoinOffer creates the campaign for an offer x site pair, or re-activates the
// existing one; the tracking code is stable for the life of the campaign.
func (d *DB) JoinOffer(ctx context.Context, offerID, siteID, trackingCode string) (campaignID, code string, err error) {
	err = d.Pool.QueryRow(ctx, `
INSERT INTO campaigns (offer_id, site_id, tracking_code)
VALUES ($1,$2,$3)
ON CONFLICT (offer_id, site_id) DO UPDATE SET status='active'
RETURNING id, tracking_code`, offerID, siteID, trackingCode).Scan(&campaignID, &code)
	return campaignID, code, err
}

type CampaignLink struct {
	CampaignID        string
	SiteID            string
	OfferID           string
	CampaignStatus    string
	OfferStatus       string
	LandingURL        string
	RefParam          string
	ProgramID         *string
	RequiresPlacement bool
	SiteDomain        string
}

// approvedGoLinkSQL is an approved placement the go link can pay before commit.
// Commit is what stores campaign_id. Until then the active campaign for this
// offer and site is the click's campaign. plugin_wait does not have to be placed.
const approvedGoLinkSQL = `pp.status = 'approved'
 AND pp.expires_at > NOW()
 AND NOT pp.restore_unconfirmed
 AND COALESCE(pp.plugin_wait, '') IN ('', 'placed')
 AND o.status = 'listed'
 AND EXISTS (
   SELECT 1 FROM campaigns c
   WHERE c.offer_id = pp.offer_id AND c.site_id = pp.site_id AND c.status = 'active'
     AND (pp.campaign_id IS NULL OR pp.campaign_id = c.id)
 )
 AND NOT EXISTS (
   SELECT 1 FROM approval_policies pol
   WHERE pol.site_id = pp.site_id AND pol.kill_switch
 )
 AND NOT EXISTS (
   SELECT 1 FROM approval_policies pol
   WHERE pol.offer_id = pp.offer_id AND pol.kill_switch
 )`

// committedClickSQL is a committed placement whose tracked link counts before
// plugin-ack. plugin-ack stores plugin_wait placed and does not gate the
// click. A pending removal, a confirmed removal, and a failed restore stay
// out. Revoked rows are not committed, so they stay out too.
const committedClickSQL = `pp.status = 'committed'
 AND NOT pp.restore_unconfirmed
 AND COALESCE(pp.plugin_wait, '') NOT IN ('remove', 'removed')
 AND o.status = 'listed'
 AND pp.campaign_id IS NOT NULL
 AND EXISTS (
   SELECT 1 FROM campaigns c
   WHERE c.id = pp.campaign_id
     AND c.site_id = pp.site_id
     AND c.offer_id = pp.offer_id
     AND c.status = 'active'
 )
 AND NOT EXISTS (
   SELECT 1 FROM approval_policies pol
   WHERE pol.site_id = pp.site_id AND pol.kill_switch
 )
 AND NOT EXISTS (
   SELECT 1 FROM approval_policies pol
   WHERE pol.offer_id = pp.offer_id AND pol.kill_switch
 )`

// PlacementClickSQL is true when GET /v1/go records a hit. Live placements,
// approved placements, and committed placements that have not been plugin-acked
// all count. Dedupe and fraud checks still run after this predicate.
const PlacementClickSQL = `EXISTS (SELECT 1 FROM placement_counts_as_live live WHERE live.id = pp.id)
 OR (` + approvedGoLinkSQL + `)
 OR (` + committedClickSQL + `)`

// PlacementRedirectSQL is the placement go-link lookup. CountsAsLive is
// PlacementClickSQL. A hit is recorded only when it is true.
const PlacementRedirectSQL = `SELECT pp.site_id::text, s.domain, s.demo, pp.post_url,
       (o.status = 'listed'), o.landing_url, COALESCE(NULLIF(o.ref_param,''),'via'),
       COALESCE(pp.campaign_id, (
         SELECT c.id FROM campaigns c
         WHERE c.offer_id = pp.offer_id AND c.site_id = pp.site_id AND c.status = 'active'
           AND (pp.campaign_id IS NULL OR pp.campaign_id = c.id)
         LIMIT 1
       ))::text, o.program_id,
       (
         ` + PlacementClickSQL + `
       )
FROM placement_proposals pp
JOIN sites s ON s.id = pp.site_id
JOIN offers o ON o.id = pp.offer_id
WHERE pp.id = $1`

// PlacementRedirect is everything GET /v1/go/<placement_id> needs to choose
// a 302 target. Found is false when the id is unknown.
type PlacementRedirect struct {
	Found        bool
	SiteID       string
	SiteDomain   string
	Demo         bool
	PostURL      string
	OfferListed  bool
	LandingURL   string
	RefParam     string
	CampaignID   string
	ProgramID    *string
	CountsAsLive bool
}

func (d *DB) LookupPlacementRedirect(ctx context.Context, placementID string) (PlacementRedirect, error) {
	var out PlacementRedirect
	var campaignID *string
	err := d.Pool.QueryRow(ctx, PlacementRedirectSQL, placementID).Scan(
		&out.SiteID, &out.SiteDomain, &out.Demo, &out.PostURL, &out.OfferListed, &out.LandingURL, &out.RefParam,
		&campaignID, &out.ProgramID, &out.CountsAsLive)
	if errors.Is(err, pgx.ErrNoRows) {
		return PlacementRedirect{}, nil
	}
	if err != nil {
		return PlacementRedirect{}, err
	}
	out.Found = true
	if campaignID != nil {
		out.CampaignID = *campaignID
	}
	return out, nil
}

// storedClickClass keeps a known class and stores anything else as unknown.
// test is a demo-site hit. It is not a paid click.
func storedClickClass(class string) string {
	switch class {
	case "verified_agent", "declared_agent", "browser", "unknown", "test":
		return class
	default:
		return "unknown"
	}
}

// RecentPlacementClick returns a hit from the same reader hash and user agent
// on this site and placement inside the dedup window. An empty hash is not a
// reader, so it never matches. An empty id means there is no recent hit.
func (d *DB) RecentPlacementClick(ctx context.Context, siteID, placementID, ipHash, userAgent, clickClass string, withinSeconds int) (string, error) {
	if ipHash == "" {
		return "", nil
	}
	clickClass = storedClickClass(clickClass)
	var id string
	err := d.Pool.QueryRow(ctx, `SELECT id::text FROM clicks
WHERE site_id=$1 AND placement_id=$2 AND ip_hash=$3 AND COALESCE(user_agent,'')=$4 AND click_class=$6
AND clicked_at >= NOW() - ($5 * INTERVAL '1 second')
ORDER BY clicked_at DESC LIMIT 1`, siteID, placementID, ipHash, userAgent, withinSeconds, clickClass).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// SiteForGoKey resolves a publisher key to the site it may speak for.
// ok is false when the key is missing or does not identify a site.
func (d *DB) SiteForGoKey(ctx context.Context, keyHash, keyPrefix string) (siteID, domain string, ok bool, err error) {
	site, err := d.GetSiteByAnyKeyHash(ctx, keyHash, keyPrefix)
	if err == nil {
		return site.ID, site.Domain, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, err
	}
	siteID, err = d.ProjectSiteKey(ctx, keyHash)
	if err == nil {
		site, err = d.GetSiteByID(ctx, siteID)
		if err != nil {
			return "", "", false, err
		}
		return site.ID, site.Domain, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, err
	}
	account, err := d.ActiveAccountKey(ctx, keyHash)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && account.SiteID == "") {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	site, err = d.GetSiteByID(ctx, account.SiteID)
	if err != nil {
		return "", "", false, err
	}
	return site.ID, site.Domain, true, nil
}

func (d *DB) GetCampaignByTrackingCode(ctx context.Context, code string) (*CampaignLink, error) {
	row := d.Pool.QueryRow(ctx, `
SELECT c.id, c.site_id, c.offer_id, c.status, o.status, o.landing_url, o.ref_param, o.program_id, c.requires_placement, s.domain
FROM campaigns c
JOIN offers o ON o.id = c.offer_id
JOIN sites s ON s.id = c.site_id
WHERE c.tracking_code=$1`, code)
	var link CampaignLink
	if err := row.Scan(&link.CampaignID, &link.SiteID, &link.OfferID, &link.CampaignStatus, &link.OfferStatus, &link.LandingURL, &link.RefParam, &link.ProgramID, &link.RequiresPlacement, &link.SiteDomain); err != nil {
		return nil, err
	}
	return &link, nil
}

func (d *DB) InsertCampaignClick(ctx context.Context, campaignID, siteID string, programID *string, ipHash, userAgent, referrer string) (string, error) {
	return d.InsertPlacementClick(ctx, campaignID, siteID, programID, ipHash, userAgent, referrer, "", "")
}

// LivePlacementForCampaign returns the placement id only when exactly one
// placement on this campaign is clickable. That is PlacementClickSQL: live,
// approved and still inside its window, or committed before plugin-ack.
// Zero or two or more return an empty id so the bare code redirects with no hit.
func (d *DB) LivePlacementForCampaign(ctx context.Context, campaignID string) (string, error) {
	var id string
	err := d.Pool.QueryRow(ctx, `SELECT COALESCE(CASE WHEN COUNT(*) = 1 THEN MIN(pp.id::text) ELSE '' END, '')
FROM placement_proposals pp
JOIN offers o ON o.id = pp.offer_id
WHERE pp.campaign_id=$1
  AND (`+PlacementClickSQL+`)`, campaignID).Scan(&id)
	return id, err
}

// PurgeClickSignals clears reader signals older than the cutoff.
func (d *DB) PurgeClickSignals(ctx context.Context, cutoff time.Time) error {
	_, err := d.Pool.Exec(ctx, `UPDATE clicks
SET ip_hash=NULL, user_agent=NULL, referrer=NULL
WHERE clicked_at < $1
  AND (ip_hash IS NOT NULL OR user_agent IS NOT NULL OR referrer IS NOT NULL)`, cutoff)
	return err
}

func (d *DB) InsertPlacementClick(ctx context.Context, campaignID, siteID string, programID *string, ipHash, userAgent, referrer, placementID, clickClass string) (string, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var snapshot []byte
	if placementID != "" {
		snapshot, err = placementClickSnapshot(ctx, tx, placementID, campaignID)
		if err != nil {
			return "", err
		}
	}
	var id string
	clickClass = storedClickClass(clickClass)
	err = tx.QueryRow(ctx, `INSERT INTO clicks(site_id,campaign_id,program_id,ip_hash,user_agent,referrer,terms_snapshot,placement_id,click_class,clicked_at)
 SELECT $1,$2,$3,$4,$5,$6,COALESCE($7::jsonb,jsonb_build_object(
 'product_id',o.product_id,'commission_type',o.commission_type,'commission_value_minor',(o.commission_value*100)::bigint,
 'currency',o.commission_currency,'cookie_duration_days',o.cookie_duration_days,'refund_window_days',o.refund_window_days)),NULLIF($8,'')::uuid,$9,$10
 FROM campaigns cam JOIN offers o ON o.id=cam.offer_id WHERE cam.id=$2 RETURNING id`,
		siteID, campaignID, programID, ipHash, userAgent, referrer, snapshot, placementID, clickClass, d.Clock().UTC()).Scan(&id)
	if err != nil {
		return "", err
	}
	return id, tx.Commit(ctx)
}

// placementClickSnapshot locks the placement and returns its terms when this
// campaign may record the hit. A committed row must already store that
// campaign. An approved row often has no campaign_id yet; the active campaign
// for its offer and site is enough. Anything else is ErrPlacementAuthority.
func placementClickSnapshot(ctx context.Context, tx pgx.Tx, placementID, campaignID string) ([]byte, error) {
	var status string
	var snapshot []byte
	err := tx.QueryRow(ctx, `SELECT pp.status, pp.terms_snapshot
FROM placement_proposals pp
WHERE pp.id=$1
  AND (
    (pp.status = 'committed' AND pp.campaign_id = $2::uuid)
    OR (
      pp.status = 'approved'
      AND pp.expires_at > NOW()
      AND NOT pp.restore_unconfirmed
      AND COALESCE(pp.plugin_wait, '') IN ('', 'placed')
      AND (pp.campaign_id IS NULL OR pp.campaign_id = $2::uuid)
      AND EXISTS (
        SELECT 1 FROM campaigns c
        WHERE c.id = $2::uuid AND c.offer_id = pp.offer_id AND c.site_id = pp.site_id AND c.status = 'active'
      )
      AND NOT EXISTS (
        SELECT 1 FROM approval_policies pol
        WHERE pol.site_id = pp.site_id AND pol.kill_switch
      )
      AND NOT EXISTS (
        SELECT 1 FROM approval_policies pol
        WHERE pol.offer_id = pp.offer_id AND pol.kill_switch
      )
    )
  )
FOR SHARE OF pp`, placementID, campaignID).Scan(&status, &snapshot)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrPlacementAuthority
		}
		return nil, err
	}
	if status != "committed" && status != "approved" {
		return nil, ErrPlacementAuthority
	}
	return snapshot, nil
}

// InsertWebhookEvent stores the raw event for replay and acts as the
// idempotency barrier: a duplicate delivery reports inserted=false.
func (d *DB) InsertWebhookEvent(ctx context.Context, provider, eventID string, payload []byte, signatureValid bool) (bool, error) {
	res, err := d.Pool.Exec(ctx, `
INSERT INTO webhook_events (provider, provider_event_id, payload, signature_valid)
VALUES ($1,$2,$3,$4)
ON CONFLICT (provider, provider_event_id) DO NOTHING`, provider, eventID, payload, signatureValid)
	if err != nil {
		return false, err
	}
	return res.RowsAffected() > 0, nil
}

func (d *DB) MarkWebhookProcessed(ctx context.Context, provider, eventID, errText string) error {
	_, err := d.Pool.Exec(ctx, `
UPDATE webhook_events SET processed_at=NOW(), error=NULLIF($3,'')
WHERE provider=$1 AND provider_event_id=$2`, provider, eventID, errText)
	return err
}

type SaleConversion struct {
	ConversionID string
	CampaignID   string
	SiteID       string
	OfferID      string
	Commission   float64
	Flagged      bool
	FlagReason   string
	TrustLevel   string
	Duplicate    bool
}

const (
	// A purchase this soon after the click is a self-referral tell.
	fraudFastPurchaseWindow = 30 * time.Second
	// More conversions than this per campaign per hour pauses the campaign.
	fraudVelocityCapPerHour = 20
)

// RecordSaleConversion joins a provider sale/renewal back to the click it came
// from, computes the commission from the offer terms, and books a pending
// ledger entry that clears after the offer's refund window. Fraud tells flag
// the conversion — flagged commissions never clear until an admin clears the
// flag — and a velocity spike pauses the campaign.
func (d *DB) RecordSaleConversion(ctx context.Context, clickID, provider, eventID, objectID, kind string, amount float64, currency string, occurredAt time.Time) (*SaleConversion, error) {
	return d.recordSale(ctx, "", clickID, provider, eventID, objectID, kind, amount, 0, 0, currency, "legacy", occurredAt, TrustSellerSignedWebhook)
}

func (d *DB) RecordStripeSale(ctx context.Context, productID, clickID, eventID, objectID string, amountMinor, grossMinor int64, currency string, liveMode bool, occurredAt time.Time) (*SaleConversion, error) {
	mode := "test"
	if liveMode {
		mode = "live"
	}
	return d.recordSale(ctx, productID, clickID, "stripe", eventID, objectID, "sale", float64(amountMinor)/100, amountMinor, grossMinor, currency, mode, occurredAt, TrustProviderVerified)
}

func (d *DB) RecordReportedSale(ctx context.Context, productID, clickID, eventID, objectID string, amountMinor int64, currency string, occurredAt time.Time) (*SaleConversion, error) {
	return d.recordSale(ctx, productID, clickID, ProviderSellerReport, eventID, objectID, "sale", float64(amountMinor)/100, amountMinor, amountMinor, currency, "legacy", occurredAt, TrustSellerReported)
}

func lockMoney(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(4150110)`)
	return err
}

func (d *DB) recordSale(ctx context.Context, productID, clickID, provider, eventID, objectID, kind string, amount float64, amountMinor, grossMinor int64, currency, paymentMode string, occurredAt time.Time, trustLevel string) (*SaleConversion, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockMoney(ctx, tx); err != nil {
		return nil, err
	}
	if objectID != "" {
		var existingID, existingTrust, existingProvider string
		err = tx.QueryRow(ctx, `SELECT cv.id::text, COALESCE(cv.trust_level,''), cv.provider FROM conversions cv
JOIN offers o ON o.id=cv.offer_id
JOIN products p ON p.id=o.product_id
WHERE cv.provider_object_id=$1 AND cv.kind IN ('sale','renewal')
AND p.maker_id = (
  SELECT p2.maker_id FROM clicks cl
  JOIN campaigns cam ON cam.id=cl.campaign_id
  JOIN offers o2 ON o2.id=cam.offer_id
  JOIN products p2 ON p2.id=o2.product_id
  WHERE cl.id=$2
)
AND cv.click_id=$2
AND upper(cv.currency)=upper($3)
AND abs(cv.amount - $4::numeric) < 0.005
ORDER BY cv.created_at DESC LIMIT 1`, objectID, clickID, currency, amount).Scan(&existingID, &existingTrust, &existingProvider)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			if existingProvider == ProviderSellerReport && trustRank(trustLevel) > trustRank(existingTrust) {
				if _, err = tx.Exec(ctx, `UPDATE conversions SET trust_level=$2, provider=$3, provider_event_id=$4 WHERE id=$1`, existingID, trustLevel, provider, eventID); err != nil {
					return nil, err
				}
				if err = tx.Commit(ctx); err != nil {
					return nil, err
				}
				return &SaleConversion{ConversionID: existingID, TrustLevel: trustLevel, Duplicate: true}, nil
			}
			stored := existingTrust
			if stored == "" {
				stored = trustLevel
			}
			return &SaleConversion{ConversionID: existingID, TrustLevel: stored, Duplicate: true}, nil
		}
	}
	var out SaleConversion
	var commissionType string
	var commissionValueMinor int64
	var refundWindowDays int
	var clickedAt time.Time
	var clickClass string
	var siteDemo bool
	err = tx.QueryRow(ctx, `
SELECT cam.id, cam.site_id, cam.offer_id,
 COALESCE(cl.terms_snapshot->>'commission_type',o.commission_type),
 COALESCE((cl.terms_snapshot->>'commission_value_minor')::bigint,(o.commission_value*100)::bigint),
 COALESCE((cl.terms_snapshot->>'refund_window_days')::int,o.refund_window_days), cl.clicked_at,
 cl.click_class, EXISTS (SELECT 1 FROM sites s WHERE s.id = cam.site_id AND s.demo)
FROM clicks cl
JOIN campaigns cam ON cam.id = cl.campaign_id
JOIN offers o ON o.id = cam.offer_id
WHERE cl.id=$1 AND ($2='' OR o.product_id::text=$2)`, clickID, productID).Scan(&out.CampaignID, &out.SiteID, &out.OfferID, &commissionType, &commissionValueMinor, &refundWindowDays, &clickedAt, &clickClass, &siteDemo)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrClickNotFound
		}
		return nil, err
	}
	// A test click, and any click on a demo site, is not a sale we can bill.
	if clickClass == "test" || siteDemo {
		return nil, ErrClickNotFound
	}
	if provider == ProviderSellerReport {
		var stored string
		qerr := tx.QueryRow(ctx, `SELECT COALESCE(cv.trust_level,'')
FROM reserved_sale_events r
JOIN conversions cv ON cv.id = r.conversion_id
WHERE r.offer_id=$1 AND r.provider_event_id=$2`, out.OfferID, eventID).Scan(&stored)
		if qerr != nil && !errors.Is(qerr, pgx.ErrNoRows) {
			return nil, qerr
		}
		if qerr == nil {
			if stored == "" {
				stored = trustLevel
			}
			return &SaleConversion{TrustLevel: stored, Duplicate: true}, nil
		}
	}
	out.Commission = commissionFor(commissionType, float64(commissionValueMinor)/100, amount)
	if productID != "" {
		commissionMinor := commissionValueMinor
		if commissionType != "flat" {
			commissionMinor = (amountMinor*commissionValueMinor + 5000) / 10000
		}
		if commissionMinor < 0 || commissionMinor > amountMinor {
			return nil, fmt.Errorf("commission exceeds eligible revenue")
		}
		out.Commission = float64(commissionMinor) / 100
	}

	// A purchase before the click is as suspicious as one seconds after it
	// (and provider timestamps truncate to seconds, so tiny negatives happen).
	// A sale in the same truncated second as the click is that click's own second.
	sameSecond := occurredAt.Truncate(time.Second).Equal(clickedAt.Truncate(time.Second))
	if interval := occurredAt.Sub(clickedAt); interval < fraudFastPurchaseWindow && !sameSecond {
		out.Flagged = true
		out.FlagReason = "implausibly fast click-to-purchase"
	}
	var recentConversions int
	if err := tx.QueryRow(ctx, `
SELECT COUNT(*) FROM conversions
WHERE campaign_id=$1 AND kind IN ('sale','renewal') AND created_at >= NOW() - INTERVAL '1 hour'`, out.CampaignID).Scan(&recentConversions); err != nil {
		return nil, err
	}
	if recentConversions >= fraudVelocityCapPerHour {
		out.Flagged = true
		out.FlagReason = "campaign conversion velocity exceeded; campaign paused"
		if _, err := tx.Exec(ctx, `UPDATE campaigns SET status='paused' WHERE id=$1`, out.CampaignID); err != nil {
			return nil, err
		}
	}

	out.TrustLevel = trustLevel
	saleConflict := `ON CONFLICT (provider, provider_event_id) WHERE provider <> 'seller_report' DO NOTHING`
	if provider == ProviderSellerReport {
		saleConflict = `ON CONFLICT (offer_id, provider_event_id) WHERE provider = 'seller_report' DO NOTHING`
	}
	err = tx.QueryRow(ctx, `
INSERT INTO conversions (offer_id, campaign_id, click_id, provider, provider_event_id, provider_object_id, kind, amount, currency, commission_amount, occurred_at, flagged, flag_reason, gross_minor,payment_mode,trust_level)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,NULLIF($13,''),NULLIF($14,0),$15,$16)
`+saleConflict+`
RETURNING id`, out.OfferID, out.CampaignID, clickID, provider, eventID, objectID, kind, amount, currency, out.Commission, occurredAt, out.Flagged, out.FlagReason, grossMinor, paymentMode, trustLevel).Scan(&out.ConversionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			var stored string
			storedQuery := `SELECT COALESCE(trust_level,'') FROM conversions WHERE provider=$1 AND provider_event_id=$2`
			storedArgs := []any{provider, eventID}
			if provider == ProviderSellerReport {
				storedQuery += ` AND offer_id=$3`
				storedArgs = append(storedArgs, out.OfferID)
			}
			if qerr := tx.QueryRow(ctx, storedQuery, storedArgs...).Scan(&stored); qerr != nil || stored == "" {
				stored = trustLevel
			}
			return &SaleConversion{TrustLevel: stored, Duplicate: true}, nil
		}
		return nil, err
	}

	if provider == ProviderSellerReport {
		if _, err = tx.Exec(ctx, `INSERT INTO reserved_sale_events (offer_id, provider_event_id, conversion_id)
VALUES ($1,$2,$3)`, out.OfferID, eventID, out.ConversionID); err != nil {
			return nil, err
		}
	}
	clearsAt := occurredAt.Add(time.Duration(refundWindowDays) * 24 * time.Hour)
	if _, err := tx.Exec(ctx, `
INSERT INTO ledger_entries (site_id, conversion_id, kind, amount, currency, status, clears_at)
VALUES ($1,$2,'commission',$3,$4,'pending',$5)`, out.SiteID, out.ConversionID, out.Commission, currency, clearsAt); err != nil {
		return nil, err
	}
	return &out, tx.Commit(ctx)
}

func (d *DB) RecordPartialRefund(ctx context.Context, provider, eventID, objectID string, cumulativeMinor int64, occurredAt time.Time, trustLevel, makerID, scopeOfferID, requestCurrency string, fullRefund bool) (*RefundOutcome, error) {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockMoney(ctx, tx); err != nil {
		return nil, err
	}
	if existing, ok, err := refundByEvent(ctx, tx, provider, eventID, makerID); err != nil || ok {
		return existing, err
	}
	matchProvider := provider != ProviderSellerReport
	if makerID == "" {
		makers, err := distinctSaleMakers(ctx, tx, provider, objectID)
		if err != nil {
			return nil, err
		}
		if len(makers) != 1 {
			return nil, ErrConversionNotFound
		}
		makerID = makers[0]
	}
	var saleID, campaignID, siteID, offerID, currency, paymentMode, saleTrust string
	var clickID *string
	var netMinor, commissionMinor, grossMinor int64
	err = tx.QueryRow(ctx, `SELECT cv.id,cv.campaign_id,cam.site_id,cv.offer_id,cv.click_id,
 (cv.amount*100)::bigint,(COALESCE(cv.commission_amount,0)*100)::bigint,cv.currency,COALESCE(cv.gross_minor,(cv.amount*100)::bigint),cv.payment_mode,COALESCE(cv.trust_level,'')
 FROM conversions cv
 JOIN campaigns cam ON cam.id=cv.campaign_id
 JOIN offers o ON o.id=cv.offer_id
 JOIN products p ON p.id=o.product_id
 WHERE cv.provider_object_id=$1 AND $1 <> '' AND cv.kind IN ('sale','renewal')
 AND p.maker_id::text=$3
 AND ($4='' OR cv.offer_id::text=$4)
 AND (NOT $5 OR cv.provider=$2)
 AND ($6='' OR upper(cv.currency)=upper($6))
 ORDER BY (cv.provider=$2) DESC, cv.created_at DESC LIMIT 1`, objectID, provider, makerID, scopeOfferID, matchProvider, requestCurrency).
		Scan(&saleID, &campaignID, &siteID, &offerID, &clickID, &netMinor, &commissionMinor, &currency, &grossMinor, &paymentMode, &saleTrust)
	if errors.Is(err, pgx.ErrNoRows) {
		if requestCurrency != "" {
			var sameSale bool
			qerr := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM conversions cv
JOIN offers o ON o.id=cv.offer_id
JOIN products p ON p.id=o.product_id
WHERE cv.provider_object_id=$1 AND $1 <> '' AND cv.kind IN ('sale','renewal')
AND p.maker_id::text=$2
AND ($3='' OR cv.offer_id::text=$3)
AND (NOT $4 OR cv.provider=$5))`, objectID, makerID, scopeOfferID, matchProvider, provider).Scan(&sameSale)
			if qerr != nil {
				return nil, qerr
			}
			if sameSale {
				return nil, ErrRefundCurrencyMismatch
			}
		}
		return nil, ErrConversionNotFound
	}
	if err != nil {
		return nil, err
	}
	if fullRefund {
		cumulativeMinor = grossMinor
	}
	priorGross, priorNet, priorCommission, err := appliedRefundTotals(ctx, tx, saleID)
	if err != nil {
		return nil, err
	}
	if cumulativeMinor <= 0 {
		out, err := insertRefund(ctx, tx, refundInsert{
			offerID: offerID, campaignID: campaignID, clickID: clickID, provider: provider, eventID: eventID, objectID: objectID,
			currency: currency, occurredAt: occurredAt, paymentMode: paymentMode, trustLevel: trustLevel, makerID: makerID, saleID: saleID,
			status: RefundRejected, reason: ReasonInvalidRefundAmount,
		})
		return commitRefund(ctx, tx, out, err)
	}
	if trustRank(trustLevel) < saleTrustRank(saleTrust) {
		amount, commission, incremental := int64(0), int64(0), int64(0)
		if cumulativeMinor > priorGross && cumulativeMinor <= grossMinor {
			amount = proratedMinor(netMinor, cumulativeMinor, grossMinor) - priorNet
			commission = proratedMinor(commissionMinor, cumulativeMinor, grossMinor) - priorCommission
			incremental = cumulativeMinor - priorGross
		}
		out, err := insertRefund(ctx, tx, refundInsert{
			offerID: offerID, campaignID: campaignID, clickID: clickID, provider: provider, eventID: eventID, objectID: objectID,
			amount: float64(amount) / 100, currency: currency, commission: float64(commission) / 100, occurredAt: occurredAt,
			grossMinor: incremental, paymentMode: paymentMode, trustLevel: trustLevel, makerID: makerID, saleID: saleID, status: RefundPendingReview, reason: ReasonRefundTrustBelowSale,
		})
		return commitRefund(ctx, tx, out, err)
	}
	if cumulativeMinor > grossMinor {
		out, err := insertRefund(ctx, tx, refundInsert{
			offerID: offerID, campaignID: campaignID, clickID: clickID, provider: provider, eventID: eventID, objectID: objectID,
			currency: currency, occurredAt: occurredAt, paymentMode: paymentMode, trustLevel: trustLevel, makerID: makerID, saleID: saleID,
			status: RefundRejected, reason: ReasonRefundExceedsRemaining,
		})
		return commitRefund(ctx, tx, out, err)
	}
	if cumulativeMinor <= priorGross {
		return &RefundOutcome{TrustLevel: trustLevel, Status: RefundDuplicate, RowStatus: RefundApplied}, nil
	}
	netDelta := proratedMinor(netMinor, cumulativeMinor, grossMinor) - priorNet
	commissionDelta := proratedMinor(commissionMinor, cumulativeMinor, grossMinor) - priorCommission
	out, err := insertRefund(ctx, tx, refundInsert{
		offerID: offerID, campaignID: campaignID, clickID: clickID, provider: provider, eventID: eventID, objectID: objectID,
		amount: float64(netDelta) / 100, currency: currency, commission: float64(commissionDelta) / 100, occurredAt: occurredAt,
		grossMinor: cumulativeMinor - priorGross, paymentMode: paymentMode, trustLevel: trustLevel, makerID: makerID, saleID: saleID, status: RefundApplied,
	})
	if err != nil || out.Status == RefundDuplicate {
		return out, err
	}
	var ledgerStatus string
	var clearsAt *time.Time
	err = tx.QueryRow(ctx, `SELECT status,clears_at FROM ledger_entries WHERE conversion_id=$1 AND kind='commission' LIMIT 1`, saleID).Scan(&ledgerStatus, &clearsAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, tx.Commit(ctx)
	}
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, `WITH cancelled AS (UPDATE payouts SET status='cancelled' WHERE status='pending' AND id IN
 (SELECT payout_id FROM ledger_entries WHERE conversion_id=$1 AND payout_id IS NOT NULL) RETURNING id)
 UPDATE ledger_entries SET payout_id=NULL WHERE payout_id IN (SELECT id FROM cancelled)`, saleID); err != nil {
		return nil, err
	}
	if ledgerStatus == "pending" && cumulativeMinor == grossMinor {
		_, err = tx.Exec(ctx, `UPDATE ledger_entries SET status='reversed' WHERE status='pending' AND conversion_id IN
  (SELECT id FROM conversions WHERE id=$1 OR refunded_conversion_id=$1)`, saleID)
	} else if commissionDelta > 0 {
		// clearsAt is the commission instant. Writing that scanned timestamptz
		// back stores the same instant on the clawback.
		_, err = tx.Exec(ctx, `INSERT INTO ledger_entries(site_id,conversion_id,kind,amount,currency,status,clears_at)
  VALUES($1,$2,'clawback',$3,$4,$5,$6)`, siteID, out.ID, -float64(commissionDelta)/100, currency, ledgerStatus, clearsAt)
	}
	if err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}

func proratedMinor(amount, refunded, total int64) int64 {
	numerator := new(big.Int).Mul(big.NewInt(amount), big.NewInt(refunded))
	numerator.Add(numerator, big.NewInt(total/2))
	return numerator.Quo(numerator, big.NewInt(total)).Int64()
}

type FlaggedConversion struct {
	ID          string
	CampaignID  string
	SiteID      string
	OfferID     string
	Provider    string
	Kind        string
	Amount      float64
	Currency    string
	Commission  float64
	FlagReason  string
	OccurredAt  time.Time
	SiteDomain  string
	ProductName string
}

func (d *DB) ListFlaggedConversions(ctx context.Context, limit int) ([]FlaggedConversion, error) {
	rows, err := d.Pool.Query(ctx, `
SELECT cv.id, cv.campaign_id, cam.site_id, cv.offer_id, cv.provider, cv.kind,
       cv.amount, cv.currency, COALESCE(cv.commission_amount,0), COALESCE(cv.flag_reason,''), cv.occurred_at,
       s.domain, p.name
FROM conversions cv
JOIN campaigns cam ON cam.id = cv.campaign_id
JOIN sites s ON s.id = cam.site_id
JOIN offers o ON o.id = cv.offer_id
JOIN products p ON p.id = o.product_id
WHERE cv.flagged
ORDER BY cv.created_at DESC
LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FlaggedConversion{}
	for rows.Next() {
		var f FlaggedConversion
		if err := rows.Scan(&f.ID, &f.CampaignID, &f.SiteID, &f.OfferID, &f.Provider, &f.Kind,
			&f.Amount, &f.Currency, &f.Commission, &f.FlagReason, &f.OccurredAt, &f.SiteDomain, &f.ProductName); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ClearConversionFlag releases a flagged conversion: the commission resumes the
// normal hold-and-clear lifecycle.
func (d *DB) ClearConversionFlag(ctx context.Context, conversionID string) (bool, error) {
	res, err := d.Pool.Exec(ctx, `
UPDATE conversions SET flagged=false, flag_reason=NULL WHERE id=$1 AND flagged`, conversionID)
	if err != nil {
		return false, err
	}
	return res.RowsAffected() > 0, nil
}

// RecommendationRedirect is the https affiliate URL behind GET /v1/go/<recommendation_id>.
// Found is false when the id is not a recommendation.
type RecommendationRedirect struct {
	Found       bool
	SiteID      string
	ArticleID   string
	ProgramID   *string
	Destination string
	Demo        bool
}

func (d *DB) LookupRecommendationRedirect(ctx context.Context, recommendationID string) (RecommendationRedirect, error) {
	var out RecommendationRedirect
	err := d.Pool.QueryRow(ctx, `
SELECT a.site_id::text, a.id::text, r.program_id::text,
       COALESCE(saa.affiliate_link, upl.affiliate_link, ap.referral_url, ap.signup_url, ap.website_url, ''),
       COALESCE(s.demo, false)
FROM recommendations r
JOIN articles a ON a.id = r.article_id
JOIN sites s ON s.id = a.site_id
LEFT JOIN affiliate_programs ap ON ap.id = r.program_id
LEFT JOIN site_affiliate_accounts saa ON saa.program_id = r.program_id AND saa.site_id = a.site_id
LEFT JOIN user_programs up ON up.id = r.user_program_id
LEFT JOIN LATERAL (
    SELECT affiliate_link FROM user_program_links WHERE user_program_id = up.id ORDER BY created_at DESC LIMIT 1
) upl ON true
WHERE r.id=$1`, recommendationID).Scan(&out.SiteID, &out.ArticleID, &out.ProgramID, &out.Destination, &out.Demo)
	if errors.Is(err, pgx.ErrNoRows) {
		return RecommendationRedirect{}, nil
	}
	if err != nil {
		return RecommendationRedirect{}, err
	}
	out.Found = true
	return out, nil
}

// RecentRecommendationClick returns a hit from the same reader hash and user
// agent on this recommendation inside the dedup window. An empty hash never
// matches. An empty id means there is no recent hit.
func (d *DB) RecentRecommendationClick(ctx context.Context, siteID, recommendationID, ipHash, userAgent, clickClass string, withinSeconds int) (string, error) {
	if ipHash == "" {
		return "", nil
	}
	clickClass = storedClickClass(clickClass)
	var id string
	err := d.Pool.QueryRow(ctx, `SELECT id::text FROM clicks
WHERE site_id=$1 AND recommendation_id=$2 AND ip_hash=$3 AND COALESCE(user_agent,'')=$4 AND click_class=$5
AND clicked_at >= $6
ORDER BY clicked_at DESC LIMIT 1`, siteID, recommendationID, ipHash, userAgent, clickClass, d.Clock().UTC().Add(-time.Duration(withinSeconds)*time.Second)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func (d *DB) InsertRecommendationClick(ctx context.Context, siteID, articleID, recommendationID string, programID *string, ipHash, userAgent, referrer, clickClass string) (string, error) {
	clickClass = storedClickClass(clickClass)
	var id string
	err := d.Pool.QueryRow(ctx, `INSERT INTO clicks (site_id, article_id, recommendation_id, program_id, user_agent, referrer, ip_hash, click_class, clicked_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id::text`,
		siteID, articleID, recommendationID, programID, userAgent, referrer, ipHash, clickClass, d.Clock().UTC()).Scan(&id)
	return id, err
}

func commissionFor(commissionType string, commissionValue, amount float64) float64 {
	var commission float64
	switch commissionType {
	case "flat":
		commission = commissionValue
	default: // percentage, recurring
		commission = amount * commissionValue / 100
	}
	return math.Round(commission*100) / 100
}
