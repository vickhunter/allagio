# Launch load report

Local only. This run did not call production.

Each request carries its own documentation address, so the production caps stay on and the handler runs the allow path. Those addresses count only for a loopback process that is not a release build.

## Real work

```
base: http://127.0.0.1:18082
fixture: http://127.0.0.1:18083
rps: 50
seconds: 300
requests: 15000
wall_s: 299.995
http_5xx: 0
transport_errors: 0
pass: true
```

### /api/preview
requests: 5000
statuses: 200:5000
p50_ms: 2.1
p95_ms: 2.6
p99_ms: 3.3
http_5xx: 0
retry_after_60: 0

### /v1/agent-tokens
requests: 5000
statuses: 201:5000
p50_ms: 3
p95_ms: 3.7
p99_ms: 4.2
http_5xx: 0
retry_after_60: 0

### /orp/join
requests: 5000
statuses: 201:5000
p50_ms: 2.8
p95_ms: 3.6
p99_ms: 4.1
http_5xx: 0
retry_after_60: 0

Pass is p95 under 2s and zero 5xx, with every response on the success status for that handler. Preview is a fetch and parse of the local fixture. Token mint and join insert a row.

## Limiter

One address, a one-second burst. This section proves HTTP 429 and Retry-After: 60. It is not the capacity number.

```
requests: 50
http_5xx: 0
limiter_proved: true
```

### /api/preview
requests: 17
statuses: 200:10, 429:7
p50_ms: 2.3
p95_ms: 24.5
p99_ms: 24.5
http_5xx: 0
retry_after_60: 7

### /v1/agent-tokens
requests: 17
statuses: 201:4, 429:13
p50_ms: 1.2
p95_ms: 11.4
p99_ms: 11.4
http_5xx: 0
retry_after_60: 13

### /orp/join
requests: 16
statuses: 201:4, 429:12
p50_ms: 1
p95_ms: 3.4
p99_ms: 3.4
http_5xx: 0
retry_after_60: 12
