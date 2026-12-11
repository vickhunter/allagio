-- D-190: one taxonomy slug on each offer. NULL means the row has no category.
-- The allowed values match catalogtax.All. There is no "other".
ALTER TABLE offers ADD COLUMN category TEXT;

ALTER TABLE offers ADD CONSTRAINT offers_category_slug CHECK (
    category IS NULL OR category IN (
        'ai-writing',
        'ai-video',
        'ai-image',
        'ai-agents-automation',
        'dev-tools',
        'hosting-cloud',
        'website-builders',
        'email-newsletter',
        'marketing-seo',
        'social-media',
        'analytics',
        'crm-sales',
        'design',
        'productivity-notes',
        'finance-invoicing',
        'ecommerce',
        'education-courses',
        'vpn-security',
        'web3',
        'creator-tools'
    )
);
