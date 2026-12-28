# Contributing

Thanks for looking. Small, focused pull requests are welcome.

## Clone and run

```bash
git clone https://github.com/vickhunter/allagio.git
cd allagio/affilio-api
docker compose up -d          # PostgreSQL on :5432
go run ./cmd/server           # API on :8080
```

The API reads `DATABASE_URL`. When it is unset, the server uses
`postgresql://affilio:password@localhost:5432/affilio`. Copy nothing secret
into the repo. Settings come from the environment (`affilio-api/internal/config`).

## Tests

```bash
cd affilio-api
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

### Every check

```bash
python3 scripts/check.py          # the jobs that your change affects
python3 scripts/check.py --all    # every job
python3 scripts/check.py handbook # one workflow
```

The command reads `.github/workflows` and runs each step in a clean copy of your last commit. It needs Docker, Go, Node 22, PHP with Composer, and Python with PyYAML. `--skip-live` leaves out the comparison with allagio.dev and says so.

Behind a proxy that uses its own certificate, run this first:

```bash
export DOCKER_BUILD_OPTIONS="$(scripts/proxied-docker-bases.sh)"
```

GitHub runs the same workflows on every pull request while the repository is public, where standard runners are [free](https://docs.github.com/en/billing/concepts/product-billing/github-actions). While it is private, it skips them. [AGENTS.md](AGENTS.md#checks-before-a-merge) says when GitHub's result is enough.

## Where to start

| If you want to… | Start here |
|---|---|
| Understand the product | [README](README.md) |
| Read the protocol | [docs/protocol/SPEC.md](docs/protocol/SPEC.md) |
| Change the API | `affilio-api/cmd/server/main.go` |
| Change the marketing site | `ui/landing/`, then `node scripts/stamp-hosted.mjs` |
| See what already shipped | [docs/internal/STATUS.md](docs/internal/STATUS.md) |
| Pick a small task | [issues/good-first-issues.md](issues/good-first-issues.md) |

## House rules

- Keep changes minimal and additive. Don't remove behavior unless that is the point of the change.
- A behavior change gets a dated note at the top of `docs/internal/STATUS.md`.
- Landing pages are stamped from `ui/landing/` into `affilio-wp/admin/build/`. Regenerate them. Don't hand-edit the stamped HTML.
- Doc twins stay in sync. `agent_docs.go` mirrors `ui/landing/public/llms.txt` and the stamped `affilio-wp/admin/build/landing-v9` text. `TestColdAgentEntrance` and `TestMarkdownTwinsMatchHTMLPages` fail when they drift.
- Migrations go in `affilio-api/internal/migrations/` in numeric order.
- Never commit credentials. `.gitleaks.toml` allowlists only fixtures that a full-history scan already proved are fake.
