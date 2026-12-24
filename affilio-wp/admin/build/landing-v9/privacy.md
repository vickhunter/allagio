Allagio · Privacy

What Allagio sends and stores.

The IP address is truncated to a /24 network or a /48 network, then HMAC-hashed with a daily salt. The raw IP is never stored, and it is scrubbed from logs. The IP hash, the user agent, and the referrer are cleared 30 days after the click.

What we count

Launch counts are daily totals of previews, MCP try calls, and signups. They store no IP address and no User-Agent. The note is docs/WHAT-WE-COUNT.md.
