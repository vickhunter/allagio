package database

import (
	"context"
	"time"
)

type DealPerformanceRow struct {
	DealID                    string   `json:"deal_id,omitempty"`
	Category                  string   `json:"category"`
	Currency                  *string  `json:"currency"`
	Clicks                    *int64   `json:"clicks"`
	VerifiedConversions       *int64   `json:"verified_conversions"`
	CommissionEarnedMinor     *int64   `json:"commission_earned_minor"`
	PayoutSettledMinor        *int64   `json:"payout_settled_minor"`
	MarketingSpendMinor       *int64   `json:"marketing_spend_minor"`
	AttributedNetRevenueMinor *int64   `json:"attributed_net_revenue_minor"`
	ROAS                      *float64 `json:"roas"`
}

// OwnerDealPerformance reports verified Base mainnet payouts and recorded
// human clicks. Without a persisted live-deal mode, a verified mainnet payout
// is the positive evidence that a non-fixture deal can enter this report.
func (d *DB) OwnerDealPerformance(ctx context.Context, ownerID string, from, to time.Time, byCategory bool) ([]DealPerformanceRow, error) {
	rows, err := d.Pool.Query(ctx, `
WITH own AS (SELECT id FROM owners WHERE `+inAccount+`),
deals AS (
	SELECT d.id,
		COALESCE(NULLIF(d.terms->'categories'->>0, ''), 'uncategorized') AS category,
		COALESCE(d.parties, d.tracking) AS tracking
	FROM orp_deals d
	WHERE (
		(d.parties IS NULL AND (d.offerer_owner IN (SELECT id FROM own) OR d.acceptor_owner IN (SELECT id FROM own)))
		OR EXISTS (SELECT 1 FROM own WHERE d.parties->'seats' @> jsonb_build_array(jsonb_build_object('owner', own.id::text)))
	)
	AND btrim(COALESCE(d.terms->>'title', ''), E' \t\r\n') NOT SIMILAR TO 'TEST( %)?'
	AND NOT d.obligations @> '[{"test_fixture":true}]'
),
money AS (
	SELECT d.id, p.currency,
		SUM(p.amount_minor) FILTER (WHERE p.payee_owner IN (SELECT id FROM own) AND p.created_at >= $2 AND p.created_at < $3) AS earned,
		SUM(p.amount_minor) FILTER (WHERE p.payee_owner IN (SELECT id FROM own) AND GREATEST(p.chain_checked_at, p.answered_at) >= $2 AND GREATEST(p.chain_checked_at, p.answered_at) < $3) AS settled,
		BOOL_OR((p.created_at >= $2 AND p.created_at < $3)
			OR (GREATEST(p.chain_checked_at, p.answered_at) >= $2 AND GREATEST(p.chain_checked_at, p.answered_at) < $3)) AS in_period,
		COUNT(*) OVER (PARTITION BY d.id) AS currencies
	FROM deals d
	JOIN orp_payouts p ON p.deal_id=d.id
	WHERE p.state='paid' AND p.chain_status='verified'
		AND p.rail IN ('usdc.base', 'x402') AND p.chain_tx LIKE 'eip155:8453:%'
	GROUP BY d.id, p.currency
),
traffic AS (
	SELECT d.id, d.category, (
		SELECT COUNT(*)
		FROM jsonb_array_elements(NULLIF(d.tracking->'clicks', 'null'::jsonb)) AS c
		WHERE c->>'class'='human'
			AND (c->>'at')::timestamptz >= $2 AND (c->>'at')::timestamptz < $3
	) AS clicks
	FROM deals d
	WHERE d.tracking->'tracking' IS NOT NULL
		AND d.tracking->'tracking' <> 'null'::jsonb
		AND d.tracking->'tracking' <> '[]'::jsonb
		AND EXISTS (SELECT 1 FROM money m WHERE m.id=d.id)
),
report AS (
	SELECT d.id, d.category, m.currency,
		CASE WHEN m.currencies=1 THEN t.clicks END AS clicks, m.earned, m.settled
	FROM money m
	JOIN deals d ON d.id=m.id
	LEFT JOIN traffic t ON t.id=m.id
	WHERE m.in_period OR (m.currencies=1 AND t.clicks > 0)
	UNION ALL
	SELECT t.id, t.category, NULL, t.clicks, NULL, NULL
	FROM traffic t
	WHERE EXISTS (
		SELECT 1 FROM money m WHERE m.id=t.id AND m.currencies>1
			AND (t.clicks > 0 OR m.in_period)
	)
)
SELECT CASE WHEN $4::boolean THEN '' ELSE id END AS deal_id, category, currency,
	SUM(clicks), SUM(earned), SUM(settled)
FROM report
GROUP BY 1, 2, 3
ORDER BY 2, 1, 3 NULLS LAST`, ownerID, from, to, byCategory)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DealPerformanceRow{}
	for rows.Next() {
		var row DealPerformanceRow
		if err := rows.Scan(&row.DealID, &row.Category, &row.Currency, &row.Clicks, &row.CommissionEarnedMinor, &row.PayoutSettledMinor); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
