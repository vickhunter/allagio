# Launch load report

Local only. This run did not call production.

Command: `node scripts/launch-load.mjs --base http://127.0.0.1:18082 --rps 50 --seconds 300 --out docs/internal/launch-load-report.md`

```
base: http://127.0.0.1:18082
rps: 50
seconds: 300
requests: 15000
wall_s: 299.98
p50_ms: 0.7
p95_ms: 1.1
p99_ms: 2.5
http_5xx: 0
transport_errors: 0
pass: true
```

Status counts:

- 201: 28
- 422: 59
- 429: 14913

The per-address caps stay on during this run. Extra token mints, joins, and previews from one address are HTTP 429, and 429 is not a 5xx. The pass line is p95 under 2s and zero 5xx.

59 of the preview reads returned 422 unreadable. `example.com` did not return a page this machine could use. That is not a 5xx.
