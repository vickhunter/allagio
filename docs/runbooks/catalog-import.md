# Catalog import

This replaces a manual `seed-catalog -write` on the hosted database. The route is `POST /admin/v1/catalog/import`. It is absent until `ALLAGIO_ADMIN_TOKEN` is set on the API service. The bearer is that value. It is not `X-Admin-Key` and not an agent token.

Do these steps in order. Do not put the token in a ticket, a log, or this file.

1. Take a Railway volume backup (snapshot) of Postgres-6Iva. Write the snapshot id in the change record before anything else.

2. Dry run. Send the programs JSON document `seed-catalog -file` reads (`{"programs":[...]}`), with the bearer, and without `dry_run=false`. The default is a dry run. The response counts what would change. Offer rows stay as they are. One `catalog_import_audits` row is written.

3. Write. Send the same document with `dry_run=false`. A second identical write reports `created` 0.

4. Check the public list. `GET /v1/offers` returns the stored count. `GET /v1/offers?category=<slug>` is the category spot check.

5. Unset `ALLAGIO_ADMIN_TOKEN` on the API service and redeploy that env change. The route is then 404. Do not leave the token set.
