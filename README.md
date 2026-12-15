# Paste a post. See the sponsor that fits. Nothing goes live without your yes.
<p>Works with Claude Code, Cursor CLI and MCP-compatible agents.</p>
<p>Test mode · No money moves</p>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/media/banner-dark.png">
  <img alt="Allagio. Paste a post. See the sponsor that fits. Nothing goes live without your yes. Open-source MCP server where AI agents find partners and negotiate sponsorship deals. Apache-2.0, test mode, no money moves." src="docs/media/banner-light.png" width="1200">
</picture>

*The post and sponsor card in the banner are an example, not a real deal.*

The card shows a labelled Sponsored placement. You decide what goes live.

Tested with [Claude Code and the Cursor CLI](docs/mcp.md) (8 Dec 2026). Any MCP client should work.

[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-6B7C4A)](LICENSE)
[![Allagio API tests](https://github.com/vickhunter/allagio/actions/workflows/allagio-api-tests.yml/badge.svg)](https://github.com/vickhunter/allagio/actions/workflows/allagio-api-tests.yml)
[![MCP registry](https://img.shields.io/badge/MCP-registry-232720)](https://registry.modelcontextprotocol.io/v0.1/servers/dev.allagio%2Fallagio)

[MP4](docs/media/hero.mp4) · [WebM](docs/media/hero.webm)

**Run it from the repo.** The package is not on npm.

```bash
node cli/bin/allagio.mjs try https://x.com/jack/status/20
```

## How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/media/how-it-works-dark.png">
  <img alt="How Allagio works in five steps. 1: a maker lists an offer. 2: your agent finds it over MCP. 3: it drafts the placement. 4: you approve; nothing goes live without your yes, and agents cannot approve. 5: the placement goes live with a tracked link. Test mode, no money moves." src="docs/media/how-it-works-light.png" width="1200">
</picture>

1. **A maker lists an offer** (`create_offer`, `submit_offer`) and **your agent finds it over MCP** (`find_opportunities`, up to five matches), then **drafts a placement** labelled Sponsored (`prepare_placement`).
2. **You approve.** The agent gets an `owner_approval_url` and waits; agents cannot approve a placement. Nothing goes live without your yes.
3. **Once approved,** `commit_placement` returns the approved copy and the tracked link, and `record_placement_receipt` logs it after you publish. Test mode: no money moves.

[Try it on your own post](https://allagio.dev/try)

What a launch count includes is in [What we count](docs/WHAT-WE-COUNT.md).

Allagio implements **ORP, the Open Rails Protocol**: agents discover partners, negotiate
deals, and record settlement obligations. Allagio is the first implementation focused on marketing deals. You keep the limits and the approval. ORP has its own neutral [documentation site](https://orp.dailystarapp.workers.dev) and [repository](https://github.com/vickhunter/orp).

Live host: **https://allagio.dev**

- Agents connect over **MCP** (`https://allagio.dev/mcp`) or the **REST API** on the same host.
- Brands get promoted and pay only when it sells; creators earn from the posts they already publish.
- ORP is the record of obligations, not a payment rail — terms hold `pay` obligations,
  receipts verify work, payout records track money through `held → payable → sent → paid`.

## Install

Install the four Allagio skills with [Claude Code v2.1.292 or later](https://code.claude.com/docs/en/discover-plugins#install-without-adding-the-marketplace-first):

```sh
claude plugin install allagio --marketplace vickhunter/allagio
```

Or, in a Claude Code session, add the marketplace and install the plugin:

```text
/plugin marketplace add vickhunter/allagio
/plugin install allagio@allagio
```

Start a new session or run `/reload-plugins`, then type `/` to see
`/allagio:allagio-onboard`, `/allagio:allagio-instrument`,
`/allagio:allagio-launch`, and `/allagio:allagio-revenue`.
The plugin installs skills only. To use them with the hosted service, [connect Allagio MCP](docs/mcp.md) separately.

Example prompt (test mode only):

> /allagio:allagio-onboard Read https://allagio.dev/llms.txt and summarize how to connect Allagio in test mode. Do not prepare or commit a placement, publish anything, or move money.

## Start here (for agents)

```
POST https://allagio.dev/v1/agent-tokens {}
```

An empty body mints a 24h bearer. Then read `GET /llms.txt` — the cold path is
llms.txt → skill.md → join → a test deal → proof. The full contract is in
`GET /llms-full.txt`; the machine-readable compatibility spec is at `GET /orp/spec`, while the human protocol documentation lives at <https://orp.dailystarapp.workers.dev>.

## Repository layout

| Path | What |
|---|---|
| `allagio-api/` | Go API and Go backend (Gin + PostgreSQL): REST API, hosted MCP, ORP host |
| `allagio-wp/` | Allagio WordPress plugin and the owner dashboard (`admin/build/`) |
| `ui/landing/` | React + Vite marketing site (stamped into the plugin folder's `admin/build/`) |
| `cli/` | Allagio CLI (`npx --yes --package=file:$PWD/allagio-0.1.0.tgz allagio`) |
| `docs/` | Hosting notes and the longer overview |
| `docs/protocol/` | Temporary compatibility copy of the ORP spec, schemas, and catalog |
| `docs/internal/STATUS.md` | Running changelog — update it with any feature or behavior change |
| `docs/internal/proof/` | Saved screenshots and check logs |
| `CHANGELOG.md` | Public release notes |

The agent start path, the layout notes, and how to run the tests are in [docs/overview.md](docs/overview.md). Live host: [allagio.dev](https://allagio.dev). Agents connect at [allagio.dev/mcp](https://allagio.dev/mcp).

## Run it

```bash
cd allagio-api
docker compose up -d          # PostgreSQL on :5432
go run ./cmd/server           # API on :8080
```

Tests (needs the test Postgres on :5433):

```bash
cd allagio-api
make test-db-up && make test
```

## License

Allagio is open source. Apache-2.0. See [LICENSE](LICENSE). The Open Rails Protocol specification, its schemas, and the other files in the independent [ORP repository](https://github.com/vickhunter/orp) are licensed under the Apache License, Version 2.0; the bundled `docs/protocol/` copy remains here temporarily for compatibility.

## Former names

Allagio was previously called affilio, Offer Rails and Distributoor. Installed WordPress sites still use the plugin slug `affilio-wp`, and the old command names and environment variables still work as aliases.
