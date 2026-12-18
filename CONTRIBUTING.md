# Contributing

Thanks for looking. Small, focused pull requests are welcome.

## Clone and run

```bash
git clone https://github.com/vickhunter/allagio.git
cd allagio/allagio-api
docker compose up -d          # PostgreSQL on :5432
go run ./cmd/server           # API on :8080
```

The API reads `DATABASE_URL`. When it is unset, the server uses
`postgresql://allagio:password@localhost:5432/allagio`. Copy nothing secret
into the repo. Settings come from the environment (`allagio-api/internal/config`).

## Tests

```bash
cd allagio-api
make test-db-up               # PostgreSQL on :5433
make test                     # handler suite
make test-db-down
```

`make ci-test` runs `go test ./...` with the coverage gate. Landing checks:

```bash
cd ui/landing
npm install
node --test --test-concurrency=1
```

Protocol schemas:

```bash
cd docs/protocol/schema
npm install
npm test
```

## Where to start

| If you want to… | Start here |
|---|---|
| Understand the product | [README](README.md) |
| Read the protocol | [docs/protocol/SPEC.md](docs/protocol/SPEC.md) |
| Change the API | `allagio-api/cmd/server/main.go` |
| Change the marketing site | `ui/landing/`, then `node scripts/stamp-hosted.mjs` |
| See what already shipped | [docs/internal/STATUS.md](docs/internal/STATUS.md) |
| Pick a small task | [issues/good-first-issues.md](issues/good-first-issues.md) |

## House rules

- Keep changes minimal and additive. Don't remove behavior unless that is the point of the change.
- A behavior change gets a dated note at the top of `docs/internal/STATUS.md`.
- Landing pages are stamped from `ui/landing/` into `allagio-wp/admin/build/`. Regenerate them. Don't hand-edit the stamped HTML.
- Doc twins stay in sync. `agent_docs.go` mirrors `ui/landing/public/llms.txt` and the stamped `allagio-wp/admin/build/landing-v9` text. `TestColdAgentEntrance` and `TestMarkdownTwinsMatchHTMLPages` fail when they drift.
- Migrations go in `allagio-api/internal/migrations/` in numeric order.
- Never commit credentials. `.gitleaks.toml` allowlists only fixtures that a full-history scan already proved are fake.
