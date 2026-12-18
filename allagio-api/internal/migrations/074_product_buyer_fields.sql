ALTER TABLE products
    ADD COLUMN buyer_summary TEXT NOT NULL DEFAULT '',
    ADD COLUMN audience_tags TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN buyer_terms_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN pricing_kind TEXT NOT NULL DEFAULT '',
    ADD COLUMN pricing_amount_minor BIGINT,
    ADD COLUMN pricing_currency TEXT NOT NULL DEFAULT '',
    ADD COLUMN pricing_billing_period TEXT NOT NULL DEFAULT '',
    ADD COLUMN pricing_source_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN pricing_checked_at TIMESTAMPTZ,
    ADD CONSTRAINT products_buyer_pricing_check CHECK (
        (pricing_currency = '' OR pricing_currency ~ '^[A-Z]{3}$')
        AND (
            (pricing_kind IN ('', 'quote') AND pricing_amount_minor IS NULL)
            OR (pricing_kind = 'free' AND (pricing_amount_minor IS NULL OR pricing_amount_minor = 0))
            OR (pricing_kind IN ('fixed', 'from') AND pricing_amount_minor IS NOT NULL
                AND pricing_amount_minor >= 0 AND pricing_currency <> '')
        )
    );
