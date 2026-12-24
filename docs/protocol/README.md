# Open Rails Protocol (ORP) 0.3

The Open Rails Protocol specification, its schemas, and the other files in docs/protocol/ are licensed under the Apache License, Version 2.0.

> This is a temporary compatibility copy. The canonical neutral protocol repository is [vickhunter/orp](https://github.com/vickhunter/orp), and the independent human documentation site is <https://orp.dailystarapp.workers.dev>.

[`implement-a-host.md`](implement-a-host.md) is the afternoon host: one command, then the conformance command, then a good and a bad envelope on `POST /orp/validate`. [`SPEC.md`](SPEC.md) is the protocol. [`schema/`](schema/) is the JSON Schema. [`sdk/`](sdk/) is a reference host and a small client, used only by the conformance suite. [`conformance/test/`](conformance/test/) is that suite. [`GAPS.md`](GAPS.md) is the ranked list of hosted pitfalls from the D-099 agent-as-user run, with the dispositions from that report. [`DECISION-repo-location.md`](DECISION-repo-location.md) records where this directory lives. [`GOVERNANCE.md`](GOVERNANCE.md) and [`SECURITY.md`](SECURITY.md) are the short notes for changes and reports.

The reference host lists L0, L1, L2, and L3 in discovery only as the subject of this suite. A failing run voids the claim. The Allagio hosted API is not this host and claims no level.

```bash
cd docs/protocol
npm ci
npm test
```

From the repository root, these commands print one row per L0–L3 check and the level reached. Exit status is 1 when that level is below `--level`.

```bash
npx --yes ./tools/orp-conformance --local
npx --yes ./tools/orp-conformance <host-url>
npx --yes ./tools/orp-conformance http://127.0.0.1:8080 --level L0
```

`--local` starts the reference host from this suite and runs every named L0–L3 check, including the in-process clock, the empty page catalog, and the provider test header. A host URL only GETs `/.well-known/orp.json` unless the host is loopback. A loopback URL receives the HTTP checks. On a URL, `L2-CLAIMS-UNCHECKED`, `L2-RECHECK`, and `L3-PAYOUT` stay skipped, because those hooks are not on the wire.

`npm test` runs the schema checks and the named tests: L0-SCHEMA, L0-HASH, L0-IDEMPOTENT, L0-REPLAY, L0-STALE, C1-UNIVERSAL-LINK-NO-ADAPTER, C2-NO-EMAIL-NO-SIGNUP, L1-PLAIN-AFTER-REVOKE, L1-NO-PII, L1-TEST-CLICKS, L1-POLICIES, L2-STEP-MODES, L2-CONSENT-HOST-ONLY, L2-NO-SELF-RECEIPT, L2-ATTESTATION-NO-REP, L2-CLAIMS-UNCHECKED, L2-RECHECK, L3-KINDS, L3-NEGOTIATE, L3-SPACE, L3-DISPUTE, L3-REPUTATION, L3-PAYOUT, INVALID-68, ORP04-REFERRAL-CHAIN, ORP04-LINK-SWAP-RING, ORP04-HOME-SALE, ORP04-BAD-SPLIT, ORP04-MEDIATOR-LEAVES, ORP04-EXPIRED-OFFER, ORP04-N2-UNCHANGED, and ORP04-PROPERTY.

ORP 0.4 is many-party deals (2 to 16 seats). The reference host and the Allagio hosted API speak 0.4 and 0.3. A valid 0.3 message is unchanged. `CLAIMS_CHECK` is unchanged.

INVALID-68 posts `schema/examples/invalid/envelope-68-shape.json`, `version-semver.json`, and `party-id-role-prefix-68.json`. Each one fails validation.

The claims mode on the reference host is an in-memory page catalog (`registerPage`). It does not fetch the network and it does not change `CLAIMS_CHECK`.

## Discovery

Allagio's POST /a2a forwards a JSON-RPC tasks/send data part that carries an ORP envelope to POST /orp. The tests of that handler do not show that this host implements Google's Agent2Agent specification.

Discovery: POST /v1/agent-tokens with {} and no key. POST /mcp with Authorization: Bearer. The configured origin is {{PUBLIC_BASE_URL}}. A2A task transport is JSON-RPC at /a2a: a tasks/send data part carries an ORP envelope. ORP, works over MCP.

POST /v1/agent-tokens is the HTTP signup. The body is {}. No key is sent. The 201 body returns access_token. POST /mcp is the MCP endpoint. It takes that access_token as Authorization: Bearer. The bearer is not an X-API-Key or X-Admin-Key. The configured base URL is the public origin. No personal data is in this section.
