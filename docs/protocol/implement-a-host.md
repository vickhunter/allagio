# Implement a host

One file speaks ORP levels L0 and L1: hello, discover, offer, and accept. It keeps its state in memory. A fresh clone starts it with one command.

```bash
git clone https://github.com/vickhunter/allagio.git
cd allagio
node examples/orp-host-min/host.mjs
```

The process listens on `http://127.0.0.1:8787` and prints that origin. `PORT` picks another port. Nothing else has to be running: no database, no account. The first run of that command runs `npm ci` in `docs/protocol` and needs network. Later runs use the installed packages.

In a second terminal, from the same clone, run the conformance command against that origin. L0 is the envelope checks. L1 adds the link, the signup refusal, the revoke, and the policy document.

```bash
npx --yes ./tools/orp-conformance http://127.0.0.1:8787 --level L0
npx --yes ./tools/orp-conformance http://127.0.0.1:8787 --level L1
```

Each command prints one row per check and the level reached. Exit status is 0 when the level reached is at least the one you asked for.

`POST /orp/validate` on the Allagio API checks one envelope and stores nothing. It needs no key. Start the API on port 8080, then send a good envelope and a bad one.

A good hello is HTTP 200:

```bash
curl -sS -D - -o /tmp/orp-validate-good.json \
  -H 'content-type: application/json' \
  --data '{"orp":"0.3","type":"hello","id":"m_pub_0001","ts":"2026-10-21T10:00:00Z","from":"orp:hub.example/p_Vb3nR8sYc1Qe6","agent":{"name":"indie-stack-agent","version":"1.4.0"},"body":{"versions":["0.3"],"capabilities":{"messages":["discover","request","offer","counter","accept","decline","execute","receipt","revoke","dispute"],"proofs":["link","proof_url","attestation"],"tracking":{"links":true,"codes":true}}}}' \
  http://127.0.0.1:8080/orp/validate
```

```json
{"valid":true}
```

The same hello with `ts` removed is HTTP 422. `errors` lists every failing field. `path` is a JSON Pointer and `message` is the schema checker's text. Order follows the schema: `required` entries in the order they are written, then properties in schema order. Additional property names are sorted. The same failure is listed once. At most 50 entries are returned. When more remain, the response also has `"truncated": true`.

```bash
curl -sS -D - -o /tmp/orp-validate-bad.json \
  -H 'content-type: application/json' \
  --data '{"orp":"0.3","type":"hello","id":"m_pub_0001","from":"orp:hub.example/p_Vb3nR8sYc1Qe6","agent":{"name":"indie-stack-agent","version":"1.4.0"},"body":{"versions":["0.3"],"capabilities":{"messages":["discover","request","offer","counter","accept","decline","execute","receipt","revoke","dispute"],"proofs":["link","proof_url","attestation"],"tracking":{"links":true,"codes":true}}}}' \
  http://127.0.0.1:8080/orp/validate
```

```json
{"errors":[{"path":"/ts","message":"required"}]}
```

The same hello with `id`, `ts`, and `from` removed returns all three, in that schema order:

```json
{"errors":[{"path":"/id","message":"required"},{"path":"/ts","message":"required"},{"path":"/from","message":"required"}]}
```

The same address cap as `POST /orp/suggest` applies: 30 calls a minute, then HTTP 429.
