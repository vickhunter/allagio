# Catalog import

This replaces a manual `seed-catalog -write` on the hosted database. The route is `POST /admin/v1/catalog/import`. It is absent until `ALLAGIO_ADMIN_TOKEN` is set on the API service. The bearer is that value. It is not `X-Admin-Key` and not an agent token.

Do these steps in order. Do not put the token in a ticket, a log, or this file.

1. Take a Railway volume backup (snapshot) of the production database. Write the snapshot id in the change record before anything else.

2. Dry run. Send one JSON document, with the bearer, and without `dry_run=false`. Both keys are required:

   `{"programs":[ ...export rows... ], "expansion":[ ...expansion rows... ]}`

   `programs` is the array `seed-catalog -file` reads. `expansion` is the same objects as `catalog/expansion.jsonl`, as a JSON array. An empty document, a missing key, raw JSONL, or any other shape is HTTP 400 and stores nothing. The default is a dry run. The response counts what would change and includes `coverage` plus `coverage_ok`. On a dry run, `coverage_ok` is the catalog after this import, including rows already stored and the rows this call would add. It is not a reading of the database before the call. It is false when any category in that planned catalog has fewer than 15 quoted or 20 total, the same gate as `seed-catalog -coverage`. Offer rows stay as they are. A dry run that would pass the gate returns `coverage_ok` true and writes no offer rows. One `catalog_import_audits` row is written. The API reads `category-map.json` and `export-why.json` from `CATALOG_DIR` (the image sets that to `/app/catalog`). `seed-catalog -file` without `-write` uses the same planned coverage when `-coverage` is set.

3. Write. Send the same document with `dry_run=false`. A second identical write reports `created` 0.

4. Check the public list. `GET /v1/offers` returns the stored count. `GET /v1/offers?category=<slug>` is the category spot check.

5. Unset `ALLAGIO_ADMIN_TOKEN` on the API service and redeploy that env change. The route is then 404. Do not leave the token set.
