# Allagio setup

One entry point installs MCP and skills, detects framework/payment dependencies
and uses the builder's existing coding agent for attribution wiring, tests and
readiness assessment. It requires Node 20+ and no separate model API key.
The hosted command runs the `allagio` bin from this host's archive. The legacy bins `offer-rails`, `affilio`, `distributoor`, and `distributoor-setup` run the same installer.

This package is prepared for release and **is not published to npm yet**. The
hosted pilot also needs its sign-in configuration before online setup works.

## Run today

From the product repository:

```sh
node /path/to/allagio/packages/allagio-setup/bin/setup.mjs --api-url https://your-hosted-pilot.example
```

When the hosted installer archive is on the origin, run:

```sh
npx --yes --package=<origin>/downloads/allagio-0.1.0.tgz allagio --api-url <origin>
```

That fetches the tarball from this host. It does not install a package from the npm registry. `allagio`, `affilio`, and `distributoor` are bins in that same archive. Nothing is registered.

## Clients

| Client | Setup behavior |
| --- | --- |
| Codex CLI | Installs project skills, uses temporary MCP URL configuration, completes browser maker OAuth, then starts an interactive integration session. Global configuration stays unchanged. Future sessions need the printed launch command or an owner-configured persistent connection. |
| Cursor | Merges `.cursor/mcp.json`, installs `.agents/skills`, then directs the builder to invoke `allagio-onboard` in Cursor. Cursor handles browser authentication. |
| Claude Code | Merges `.mcp.json`, installs `.claude/skills`, then starts Claude when installed in an interactive terminal. Claude handles MCP approval and browser authentication. |
| Other agents | `--client skill` installs portable `.agents/skills`; use the agent's native hosted MCP connection. |

`--client auto` prefers existing project client directories, then an installed
Codex or Claude CLI. Use `--client` for projects with several clients.
`--website` supplies a known deployed product URL; `--project` selects the target
repository. `--install-only` prepares files without launching an agent.
Non-interactive runs also stop after installation.

`--offline` prepares files without checking the server. Authentication and actual
product integration remain pending. Existing unrelated MCP entries are preserved;
conflicting Allagio entries, malformed JSON, custom skills and symbolic-link
write paths cause a clear error. The installer uploads no source or secrets.
Once launched, the user's agent follows its provider's data processing settings.

Rerun setup for the same client to replace unmodified older installer skills with
the Allagio-named skills. Modified skills are preserved and must be reviewed
before the upgrade can proceed.

The skill reuses products, preserves checkout metadata, directs the owner to
connect Stripe in its owner form and reports separate evidence for code tests,
deployed readiness, payment configuration and an actual test purchase/refund.

## Verify

`npm test` checks config preservation, retry behavior, skill conflicts, path
safety, OAuth metadata validation and offline CLI execution. `npm pack` bundles
all four skills from `allagio-plugin/skills/`, including
`allagio-revenue`. No runtime packages are required. Full integration by a real builder agent is still a pilot check.
