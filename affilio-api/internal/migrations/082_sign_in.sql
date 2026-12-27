CREATE TABLE IF NOT EXISTS owner_identities (
    issuer TEXT NOT NULL,
    subject TEXT NOT NULL,
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    PRIMARY KEY (issuer, subject)
);
CREATE INDEX IF NOT EXISTS owner_identities_owner ON owner_identities(owner_id);

CREATE TABLE IF NOT EXISTS owner_email_codes (
    state_hash VARCHAR(64) PRIMARY KEY,
    code_hash VARCHAR(64) NOT NULL,
    email TEXT NOT NULL,
    return_to TEXT NOT NULL,
    link_issuer TEXT NOT NULL DEFAULT '',
    link_subject TEXT NOT NULL DEFAULT '',
    link_name TEXT NOT NULL DEFAULT '',
    tries INT NOT NULL DEFAULT 0,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS owner_email_codes_email ON owner_email_codes(email, created_at);
CREATE INDEX IF NOT EXISTS owner_email_codes_created ON owner_email_codes(created_at);
