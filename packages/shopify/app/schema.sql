CREATE TABLE IF NOT EXISTS allagio_clients (
  redirect_uri TEXT PRIMARY KEY,
  client_id TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS allagio_connect_requests (
  state TEXT PRIMARY KEY,
  shop TEXT NOT NULL,
  verifier TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS allagio_connections (
  shop TEXT PRIMARY KEY,
  access_token TEXT NOT NULL,
  refresh_token TEXT NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL,
  needs_sign_in BOOLEAN NOT NULL DEFAULT FALSE,
  uninstalled BOOLEAN NOT NULL DEFAULT FALSE,
  erase BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE TABLE IF NOT EXISTS allagio_listings (
  shop TEXT NOT NULL,
  shopify_product_id TEXT NOT NULL,
  title TEXT NOT NULL,
  product_id UUID NOT NULL,
  offer_id UUID,
  commission_percent NUMERIC(5,2) NOT NULL,
  refund_window_days INT NOT NULL,
  fixes JSONB NOT NULL DEFAULT '[]',
  PRIMARY KEY (shop, shopify_product_id)
);

CREATE TABLE IF NOT EXISTS allagio_order_jobs (
  shop TEXT NOT NULL,
  order_id BIGINT NOT NULL,
  revision INT NOT NULL DEFAULT 1,
  attempts INT NOT NULL DEFAULT 0,
  next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  problem TEXT,
  PRIMARY KEY (shop, order_id)
);

CREATE INDEX IF NOT EXISTS allagio_order_jobs_due ON allagio_order_jobs (next_attempt_at) WHERE problem IS NULL;
