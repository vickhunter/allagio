# Affilio API Production Deployment

## Scope
This guide covers production deployment for `affilio-api` and required integration points with the WordPress plugin.

## Prerequisites
- PostgreSQL 15+ reachable from API runtime.
- Container runtime (Docker/Kubernetes) or a host runtime for the Go binary.
- TLS termination in front of the API (reverse proxy or load balancer).
- Secure secrets storage for API keys and database credentials.

## Required Environment Variables
- `PORT` (default: `8080`)
- `DATABASE_URL` (required)
- `ADMIN_API_KEY` (required for discovery/admin routes)
- `API_KEY_SECRET` (required for site registration workflows; `GIN_MODE=release` refuses an empty value or `dev-secret`)
- `GIN_MODE` (`release` also refuses `ALLOWED_ORIGINS=*`)

## Optional Environment Variables
- `CLAUDE_API_KEY` (enable AI classification/generation)
- `CLAUDE_MODEL` (default in config)
- `CLAUDE_API_URL` (defaults to Anthropic endpoint)
- `CLAUDE_API_VERSION` (defaults to `2023-06-01`)
- `ALLOWED_ORIGINS` (if CORS restrictions are required)
- `TRUSTED_PROXIES` (comma-separated proxy IPs or CIDRs; empty ignores forwarded client IP headers). On Render, trust the Cloudflare ranges in front of the load balancer and add the observed Render proxy range if the client IP never changes. See [HOSTING.md](../docs/HOSTING.md). Do not set `0.0.0.0/0`.
- `TRUSTED_PLATFORM` (the header the host fills with the visitor's address). On Railway set `X-Real-IP` and leave `TRUSTED_PROXIES` empty. Railway replaces any `X-Real-IP` a visitor sends. The last `X-Forwarded-For` address on Railway is its own and changes between requests, so trusting the proxy range would let a visitor avoid the rate limits. Set it only where the host replaces the header.
- `CLAIMS_CHECK` (optional). Leave unset. Hosted is `GIN_MODE=release`, the same signal as the production startup guard, and that default is `stub`: an untrusted offer stays in review with the message "Claims are not checked yet." `off-local` keeps the four listing checks and is refused when `GIN_MODE=release`. `real` is allowed in release and compares the listing card with the merchant page, including meta, Open Graph, and JSON-LD on a client-rendered page. Leave it unset until that flip is approved. Do not set `off-local` on a hosted server.

## Database Migration Order
Run migrations in this exact order, before the new binary starts. `033_click_classes.sql` adds `clicks.click_class`. The new binary reads that column on every go-link hit and digest, so apply `033_click_classes.sql` before the new binary starts. `034_refund_trust.sql` adds `conversions.trust_level`, `conversions.refund_status`, and `conversions.refund_reason`. The new binary reads those columns on every sale, refund, earnings, and digest response, so apply `034_refund_trust.sql` before the new binary starts. `035_refund_seller_scope.sql` replaces the global `(provider, provider_event_id)` unique constraint with a provider-wide index for signed webhooks and an offer-scoped index for `seller_report`. Sale and refund inserts use those indexes, so apply `035_refund_seller_scope.sql` before the new binary starts. `036_refund_sale_link.sql` adds `conversions.refunded_conversion_id`. Refund inserts write that column, so apply `036_refund_sale_link.sql` before the new binary starts. `037_reserved_sale_events.sql` reserves a seller-report event id. Sale inserts write that table, so apply `037_reserved_sale_events.sql` before the new binary starts. `038_timestamptz_instants.sql` converts `clicks.clicked_at`, `conversions.occurred_at`, and `ledger_entries.clears_at` to `timestamptz` with `USING col AT TIME ZONE 'UTC'`. Before applying it, run `SHOW timezone` and stop unless the result is `UTC`, `Etc/UTC`, `GMT`, `Etc/GMT`, or `Etc/Universal`. The migration and the down script both refuse any other session, because stored faces are read as UTC. The guard and the alters are one transaction. Apply the file with `psql -v ON_ERROR_STOP=1 -1 -f internal/migrations/038_timestamptz_instants.sql` so a failed guard stops the script. The new binary reads and writes those columns as instants, so apply `038_timestamptz_instants.sql` before the new binary starts, in that UTC session. The hand-written reverse is `internal/migrations/down/038_timestamptz_instants.sql` and is not applied automatically. Apply the down script in a UTC session with the same `psql -v ON_ERROR_STOP=1 -1 -f` flags. If `AUTO_MIGRATE=true`, the process checks `SHOW timezone` before it applies anything and exits with `AUTO_MIGRATE refuses to start because the session TimeZone is ...` when the session is not `UTC`, `Etc/UTC`, `GMT`, `Etc/GMT`, or `Etc/Universal`. That check does not change the session to UTC. A server-level `timezone` of `Europe/Rome` in `postgresql.conf` produces that refusal on a connection that does not set `TimeZone` in the DSN or `PGOPTIONS`. Confirm with `SHOW timezone` on a fresh connection that has neither override. `AUTO_MIGRATE` stays off unless it is set to `true`.
1. `internal/migrations/001_initial.sql`
2. `internal/migrations/002_seed_programs.sql`
3. `internal/migrations/003_add_user_program_id.sql`
4. `internal/migrations/004_discovery_reviews.sql`
5. `internal/migrations/005_api_key_rotation.sql`
6. `internal/migrations/006_recommendation_status_guardrails.sql`
7. `internal/migrations/007_distributoor_core.sql`
8. `internal/migrations/008_attribution_payouts.sql`
9. `internal/migrations/009_scale_fraud_trust.sql`
10. `internal/migrations/010_audit_events.sql`
11. `internal/migrations/011_hash_api_keys.sql`
12. `internal/migrations/012_agent_revenue_poc.sql`
13. `internal/migrations/013_hosted_identity.sql`
14. `internal/migrations/014_verified_stripe_connections.sql`
15. `internal/migrations/015_site_owner_connection.sql`
16. `internal/migrations/016_placement_removed_at.sql`
17. `internal/migrations/017_owner_attribution_source.sql`
18. `internal/migrations/018_d032_agent_entry.sql`
19. `internal/migrations/019_d032_account_keys.sql`
20. `internal/migrations/020_d032_kill_switch.sql`
21. `internal/migrations/021_d032_interface.sql`
22. `internal/migrations/022_d032_restore.sql`
23. `internal/migrations/023_d032_plugin_restore.sql`
24. `internal/migrations/024_d032_plugin_placed.sql`
25. `internal/migrations/025_d032_plugin_failed.sql`
26. `internal/migrations/026_d032_failed_action.sql`
27. `internal/migrations/027_d032_restore_unconfirmed.sql`
28. `internal/migrations/028_d032_placement_live.sql`
29. `internal/migrations/029_d032_post_url.sql`
30. `internal/migrations/030_d032_ui_wiring.sql`
31. `internal/migrations/031_d032_committed_live_plugin_keys.sql`
32. `internal/migrations/032_d032_box_identity.sql`
33. `internal/migrations/033_click_classes.sql`
34. `internal/migrations/034_refund_trust.sql`
35. `internal/migrations/035_refund_seller_scope.sql`
36. `internal/migrations/036_refund_sale_link.sql`
37. `internal/migrations/037_reserved_sale_events.sql`
38. `internal/migrations/038_timestamptz_instants.sql`
39. `internal/migrations/039_landing_events.sql`
40. `internal/migrations/040_operator_approval.sql`
41. `internal/migrations/041_d063b_domain_verification.sql`
42. `internal/migrations/042_d062_step_modes.sql`
43. `internal/migrations/043_demo_test_clicks.sql`

Notes:
- `002_seed_programs.sql` uses upsert semantics on `slug`.
- `005_api_key_rotation.sql` adds key rotation support and audit table.
- `033_click_classes.sql` must run before the new binary. A binary that starts first will fail reads and writes that use `clicks.click_class`.
- `034_refund_trust.sql` must run before the new binary. A binary that starts first will fail reads and writes that use `conversions.trust_level` or `conversions.refund_status`.
- `035_refund_seller_scope.sql` must run before the new binary. A binary that starts first will fail sale and refund inserts that rely on the seller-scoped event index.
- `036_refund_sale_link.sql` must run before the new binary. A binary that starts first will fail refund inserts that write `conversions.refunded_conversion_id`.
- `037_reserved_sale_events.sql` must run before the new binary. A binary that starts first will fail seller-report sale inserts that write `reserved_sale_events`.
- `038_timestamptz_instants.sql` must run before the new binary, and only after `SHOW timezone` is `UTC` (or `Etc/UTC`, `GMT`, `Etc/GMT`, or `Etc/Universal`). The script refuses any other session. Apply it with `psql -v ON_ERROR_STOP=1 -1 -f`. A binary that starts first compares those instants as `timestamptz` against `timestamp without time zone` columns. The down script in `internal/migrations/down/` is manual only, has the same UTC-session guard, and uses the same `psql` flags. `AUTO_MIGRATE=true` refuses to start, with `AUTO_MIGRATE refuses to start because the session TimeZone is ...`, when that session is not one of those names. It does not set the session to UTC. Check the server default with `SHOW timezone` on a fresh connection that does not set a DSN `TimeZone` or `PGOPTIONS`. Leave `AUTO_MIGRATE` off in production.
- `039_landing_events.sql` creates `landing_events` for `POST /api/events`. Apply it by hand before conversion events are recorded. The landing pages and the zip download keep working before it is applied. Locally the event rate limit uses the socket address (`TRUSTED_PROXIES` empty). Render sets `RENDER=true`; the limit then uses the rightmost `X-Forwarded-For` address Render appends, not the caller-supplied left side and not the proxy socket. Set `TRUSTED_PLATFORM` only when a dedicated client-IP header should be the key instead. Leave `AUTO_MIGRATE` off in production.
- `040_operator_approval.sql` allows `approved_by_kind` `operator` on a placement. Apply it before the new binary: `POST /v1/offer-review/placements/:id/approve` writes that value and fails while the old check is still in place. An owner session still records `owner`. Leave `AUTO_MIGRATE` off in production.
- `041_d063b_domain_verification.sql` adds `sites.verification_token`, `sites.verified_at`, and `sites.verification_host`. Apply it by hand before domain verification. Existing sites stay unverified. `AUTO_MIGRATE` stays off unless it is set to `true`.
- `042_d062_step_modes.sql` adds `agent_step_modes` and `agent_step_approvals`. Apply it by hand before step modes are read or written. The script does not rewrite existing rows. It is safe to run more than once. Leave `AUTO_MIGRATE` off in production. A site or owner with no saved row reads `placement_publish` as `ask`. The other steps stay `auto`. See `047_d093b_placement_publish_ask.sql`.
- `047_d093b_placement_publish_ask.sql` inserts one site-scoped row with `placement_publish` `ask` for each site that has no site row and no owner-wide row. A stored row, including `auto`, is left as stored. Apply it by hand. It is safe to run more than once. `AUTO_MIGRATE` stays off unless it is set to `true`.
- `043_demo_test_clicks.sql` adds `sites.demo` (default false) and allows `clicks.click_class` `test`. Apply it by hand before a binary that records demo go links. Existing sites stay non-demo. Existing clicks keep their class. It is safe to run more than once. Leave `AUTO_MIGRATE` off in production.
- `078_deal_permissions.sql` must run before the new binary, which reads the new columns on every deal and step. It adds the deal steps to `agent_step_modes`, and the tables for limits, monthly spend and held messages. Stored choices are kept, and `accept` starts on `ask`. It is safe to run more than once.

- `082_sign_in.sql` must run before the new binary, which reads both new tables on every sign-in.

## Build and Release
1. Build image:
   - `docker build -t affilio-api:<tag> .`
2. Push image to registry.
3. Deploy container with env vars above and network access to PostgreSQL.
4. Ensure health endpoint is reachable:
   - `GET /health` -> `{"status":"ok"}`

## Runtime Hardening
- Restrict inbound access to:
  - Public API routes via `X-API-Key`.
  - Admin routes via `X-Admin-Key` only (`/v1/program-discovery/*`, `DELETE /v1/sites`).
- Rotate site API keys periodically:
  - `POST /v1/program-discovery/sites/rotate-key`
- Store `ADMIN_API_KEY` outside source control.
- Enable request logging and central log collection.

## Branch Protection (Required Check)
Configure branch protection to require the CI test check:
1. Export variables:
   - `GITHUB_OWNER=<org-or-user>`
   - `GITHUB_REPO=<repo-name>`
   - Optional: `BRANCH_NAME=main` (defaults to `main`)
2. Run:
   - `cd affilio-api && make branch-protect`

This applies protection requiring the `affilio-api-tests` status check.

## WordPress Integration Steps
1. Deploy/upgrade API first.
2. In WordPress admin, set:
   - API URL
   - Site API key
3. Validate plugin flows:
   - Scan single post
   - Generate recommendation content
   - Insert and confirm
   - Click tracking + dashboard analytics

## Post-Deploy Validation Checklist
- `GET /health` returns 200.
- `POST /v1/scan/single` succeeds with valid `X-API-Key`.
- `GET /v1/track/summary?days=7` returns analytics payload.
- `GET /v1/track/trends?days=7` returns trend payload.
- Admin discovery endpoints require valid `X-Admin-Key`.

## Rollback
If deployment fails:
1. Roll back application image to last known good tag.
2. Keep schema changes in place unless a migration introduces breaking behavior.
3. Revert config changes (API keys, CLAUDE config, CORS) if they caused the issue.

If rollback requires DB rollback:
- Prefer forward-fix migration over destructive schema rollback.
- Snapshot database before any manual rollback actions.

## Owner Sign-In

People sign in at `/auth/login` with Google, or with a six-digit code sent by email. Either one can be left out.

**Google**
1. In Google Cloud, create an OAuth client of type "Web application". Its redirect URI is `https://<your domain>/auth/callback`. Publish the consent screen, or only listed test users can sign in. Allagio asks for name and email only.
2. Set `OIDC_ISSUER=https://accounts.google.com`, `OIDC_CLIENT_ID` and `OIDC_CLIENT_SECRET` on the API service.

Any other OpenID Connect service works the same way with its own issuer. It has to report a verified email.

**Email codes**
1. Pick a mail service that speaks SMTP and verify your domain there. Port 465 uses TLS from the start, other ports use STARTTLS.
2. Set `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD` and `SIGN_IN_FROM`, for example `Allagio <signin@example.com>`. Without `SIGN_IN_FROM`, codes come from `DIGEST_FROM`.

For Cloudflare: host `smtp.mx.cloudflare.net`, port `465`, user `api_token`, and an API token with "Email Sending: Edit" as the password. Mail to people outside your account needs the Workers Paid plan.

Codes are off while `SMTP_HOST` is empty, or while `SMTP_USER` is set without a password. `/auth/login` then goes straight to the provider. At most 1,000 codes are sent in 24 hours, and one visitor can ask for 20 in an hour.

**Changing the sign-in service**

An account opens with any sign-in that proves its email address: a code, a Gmail address, or a Google Workspace address. For another address behind a Google account, Allagio asks for a code once. So turn email codes on before you change `OIDC_ISSUER`, and nobody loses their account.

Apply `082_sign_in.sql` before the new binary. It adds two tables and changes no existing row.

## ORP Outcome Worker (Railway cron)

The weekly `outcome` sweep (ORP SPEC 14.1) runs as a second Railway service from the same repo and Dockerfile — no image or build change is needed.

- Create a new service on the existing project, same repo, same Dockerfile.
- Start command: `/bin/affilio outcomes`
- Cron schedule: `0 6 * * *` — daily is fine; the sweep only emits when a deal's last period is at least 7 days old, plus one `final` per ended deal.
- Env vars: same `DATABASE_URL` and `PUBLIC_BASE_URL` as the API service. `PUBLIC_BASE_URL` sets the host party id (`orp:<host>/host`) on the `from` field, so it must match the API's value.
- No public domain, no port, no HTTP config. The subcommand connects, sweeps once, logs `outcome sweep done: deals=… sent=… finals=…`, and exits non-zero only on a database error.
- Migrations stay owned by the API service; the worker never runs them.

## Operational Notes
- `go.sum` generation may require network in local environments.
- In restricted environments, set:
  - `GOTOOLCHAIN=local`
  - `GOCACHE=/tmp/go-cache`
  - `GOMODCACHE=/tmp/go-mod-cache`
