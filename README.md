# Allagio

Your agent finds a sponsor for your post and shows it as a native card.

[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-6B7C4A)](LICENSE)
[![CI](https://github.com/vickhunter/allagio/actions/workflows/affilio-api-tests.yml/badge.svg)](https://github.com/vickhunter/allagio/actions/workflows/affilio-api-tests.yml)
[![MCP registry](https://img.shields.io/badge/MCP-registry-232720)](https://registry.modelcontextprotocol.io/v0.1/servers/dev.allagio%2Fallagio)

![Paste a public X post. The native card appears with a sponsored offer under it.](docs/media/hero.gif)

[MP4](docs/media/hero.mp4) · [WebM](docs/media/hero.webm)

**Run it from the repo.** The package is not on npm.

```bash
cd affilio-api && docker compose up -d && go run ./cmd/server
```

[Try it on your own post](https://allagio.dev/#post-preview)

Test mode, no money moves.

## In this repo

| Path | What |
|---|---|
| `affilio-api/` | Go API, hosted MCP, and the protocol host |
| `affilio-wp/` | WordPress plugin and the owner dashboard |
| `ui/landing/` | Marketing site |
| `docs/` | Protocol, hosting, and the longer overview |

The agent start path, the layout notes, and how to run the tests are in [docs/overview.md](docs/overview.md). Live host: [allagio.dev](https://allagio.dev). Agents connect at [allagio.dev/mcp](https://allagio.dev/mcp).

## License

Apache-2.0. See [LICENSE](LICENSE). The protocol spec is Apache-2.0 too ([docs/protocol/LICENSE](docs/protocol/LICENSE)).
