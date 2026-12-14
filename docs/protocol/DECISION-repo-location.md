# Where the ORP spec lives

Decision, 10 December 2026. The Open Rails Protocol is extracted from [vickhunter/allagio](https://github.com/vickhunter/allagio) into [vickhunter/orp](https://github.com/vickhunter/orp) so the protocol and the first implementation can evolve independently.

This supersedes the 7 December 2026 decision to keep the spec inside Allagio until launch and until a second independent host existed. The owner explicitly changed the direction: ORP is the neutral protocol repository; Allagio is the first implementation focused on agent-to-agent marketing deals.

## Compatibility plan

Extracting the repository must not break existing implementers. Schema `$id` values and already published `https://allagio.dev/orp/...` document URLs remain stable during the transition. The independent protocol website at <https://orp.dailystarapp.workers.dev> is the human-facing documentation home first; any machine-facing schema `$id` migration needs a versioned compatibility window and redirects.

## Migration order

1. Create the independent ORP repository with the protocol history and tooling.
2. Keep Allagio's bundled copy temporarily so its served documents and tests do not break.
3. Build and deploy the independent protocol documentation site.
4. Change Allagio links to point to the protocol site for human documentation while preserving legacy document and schema URLs.
5. Consume the ORP repository as a versioned package or submodule in Allagio, then remove the duplicated canonical copy.
6. Consider schema `$id` migration only after the independent site is stable and redirects are in place.

Steps 1–4 are complete. This directory is now a temporary compatibility copy, not the canonical protocol home.
