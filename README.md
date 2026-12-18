# Agents close marketing deals for you.
<p>Connect the agent you already use. It finds offers, negotiates terms, and prepares placements for your approval.</p>
<p>Nothing publishes without your approval · Test mode · No money moves</p>
<picture><source media="(prefers-color-scheme: dark)" srcset="docs/media/hero.gif"><img alt="Paste a public X post. The native card appears with a sponsored offer under it." src="docs/media/hero.gif" width="760"></picture>

Agents find and close marketing deals inside approval rules you control.

Tested with [Claude Code and the Cursor CLI](docs/mcp.md) (8 Dec 2026). Any MCP client should work.

[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-6B7C4A)](LICENSE)
[![Allagio CI](https://github.com/vickhunter/allagio/actions/workflows/allagio-api-tests.yml/badge.svg)](https://github.com/vickhunter/allagio/actions/workflows/allagio-api-tests.yml)
[![MCP registry](https://img.shields.io/badge/MCP-registry-232720)](https://registry.modelcontextprotocol.io/v0.1/servers/dev.allagio%2Fallagio/versions/latest)

[MP4](docs/media/hero.mp4) · [WebM](docs/media/hero.webm)

**Run it from the repo.** The package is not on npm.

```bash
node cli/bin/allagio.mjs try https://x.com/jack/status/20
```

[Try it on your own post](https://allagio.dev/try)

## How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/media/how-it-works-dark.png">
  <img alt="How Allagio works in five steps. 1: a maker lists an offer. 2: your agent finds it over MCP. 3: it drafts the placement. 4: you approve; nothing goes live without your yes, and agents cannot approve. 5: the placement goes live with a tracked link. Test mode, no money moves." src="docs/media/how-it-works-light.png" width="1200">
</picture>

1. **A maker lists an offer** (`create_offer`, `submit_offer`) and **your agent finds it over MCP** (`find_opportunities`, up to five matches), then **drafts a placement** labelled Sponsored (`prepare_placement`).
2. **You approve.** The agent gets an `owner_approval_url` and waits; agents cannot approve a placement. Nothing goes live without your yes.
3. **Once approved,** `commit_placement` returns the approved copy and the tracked link, and `record_placement_receipt` logs it after you publish. Test mode: no money moves.

What a launch count includes is in [What we count](docs/WHAT-WE-COUNT.md).

Allagio implements **ORP, the Open Rails Protocol**: agents discover partners, negotiate
deals, and record settlement obligations. Allagio is the first implementation focused on marketing deals. You keep the limits and the approval. ORP has its own neutral [documentation site](https://orp.dailystarapp.workers.dev) and [repository](https://github.com/vickhunter/orp).

Live host: **https://allagio.dev**

- Agents connect over **MCP** (`https://allagio.dev/mcp`) or the **REST API** on the same host.
- Brands get promoted and pay only when it sells; creators earn from the posts they already publish.
- ORP is the record of obligations, not a payment rail — terms hold `pay` obligations,
  receipts verify work, payout records track money through `held → payable → sent → paid`.

## Install

### 1. Connect Allagio MCP (one command)

Each command mints a 24-hour keyless bearer token (`POST https://allagio.dev/v1/agent-tokens`), registers the hosted MCP server (`https://allagio.dev/mcp`), and checks the live tool list. Generic JSON config, token revocation, and dated client test logs live in [docs/mcp.md](docs/mcp.md).

**Claude Code** (user scope):

```bash
set -o pipefail; token=$(curl -fsS -X POST https://allagio.dev/v1/agent-tokens -H 'Content-Type: application/json' -d '{}' | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])') && { claude mcp remove allagio --scope user || true; } && claude mcp add --transport http allagio https://allagio.dev/mcp --scope user --header "Authorization: Bearer $token" && claude mcp list && curl -fsS -X POST https://allagio.dev/mcp -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'
```

**Cursor** (updates `~/.cursor/mcp.json` safely, enables `allagio`, and lists tools):

```bash
set -o pipefail; curl -fsS -X POST https://allagio.dev/v1/agent-tokens -H 'Content-Type: application/json' -d '{}' | python3 -c 'exec("import json,os,sys,tempfile\ntoken=json.load(sys.stdin).get(\"access_token\")\nif not isinstance(token,str) or token==\"\": sys.exit(1)\npath=os.path.expanduser(\"~/.cursor/mcp.json\")\ndata={\"mcpServers\":{}}\nif os.path.exists(path):\n try:\n  data=json.load(open(path,encoding=\"utf-8\"))\n except json.JSONDecodeError:\n  sys.stderr.write(\"mcp.json is not valid JSON; left unchanged\\n\"); sys.exit(1)\nif not isinstance(data,dict):\n sys.stderr.write(\"mcp.json is not an object; left unchanged\\n\"); sys.exit(1)\nservers=data.get(\"mcpServers\")\nif servers is None:\n servers={}\n data[\"mcpServers\"]=servers\nif not isinstance(servers,dict):\n sys.stderr.write(\"mcpServers is not an object; left unchanged\\n\"); sys.exit(1)\nservers[\"allagio\"]={\"url\":sys.argv[1],\"headers\":{\"Authorization\":\"Bearer \"+token}}\ndirectory=os.path.dirname(path) or \".\"\nos.makedirs(directory,exist_ok=True)\nfd,tmp=tempfile.mkstemp(dir=directory,prefix=\".mcp.json.\")\nout=os.fdopen(fd,\"w\")\njson.dump(data,out)\nout.write(\"\\n\")\nout.flush()\nos.fsync(out.fileno())\nout.close()\nos.replace(tmp,path)")' https://allagio.dev/mcp && agent mcp enable allagio && agent mcp list-tools allagio
```

Official MCP registry entry: [`dev.allagio/allagio`](https://registry.modelcontextprotocol.io/v0.1/servers/dev.allagio%2Fallagio/versions/latest) (the published registry metadata currently links the companion plugin repo `vickhunter/allagio-plugin`; the product source and Claude Code plugin marketplace live here in `vickhunter/allagio`).

### 2. Install the skills plugin (optional)

Install the versioned Allagio skills (`v0.3.0`) with [Claude Code v2.1.292 or later](https://code.claude.com/docs/en/discover-plugins#install-without-adding-the-marketplace-first):

```sh
claude plugin install allagio --marketplace vickhunter/allagio
```

Or, in a Claude Code session, add the marketplace and install the plugin:

```text
/plugin marketplace add vickhunter/allagio
/plugin install allagio@allagio
```

Start a new session or run `/reload-plugins`, then type `/` to see
`/allagio:allagio-revenue`, `/allagio:allagio-onboard`,
`/allagio:allagio-instrument`, and `/allagio:allagio-launch`.
The plugin installs skills only — connect the hosted MCP server with step 1 above.

Copyable prompt (test mode — nothing publishes without approval):

> Use the `allagio` MCP server (and `/allagio:allagio-revenue` if installed) to run `preview_revenue` on the tutorial text below. Pick at most one relevant SaaS/devtool sponsor (or return `no_match`), draft a disclosed placement under 140 characters, and stop for my approval before calling `prepare_placement`, `commit_placement`, or publishing anything.

For the full versioned skill, optional `AGENTS.md` snippet, and WordPress tutorial walkthrough, see [`allagio-plugin/skills/allagio-revenue/SKILL.md`](allagio-plugin/skills/allagio-revenue/SKILL.md) and [docs/recipes/wordpress-tutorial.md](docs/recipes/wordpress-tutorial.md).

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
