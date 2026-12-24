# Status

Add a dated note at the top for each behavior change.

## User program validation (D-208)

`POST /v1/user-programs` requires a nonblank `name` (up to 255 characters) and a valid `domain` unique to the site. Pasted HTTP(S) URLs contribute only the host and optional port. Internationalized domains use their ASCII DNS form. The optional `affiliate_link` may be blank or an HTTP(S) URL up to 512 characters. Invalid requests return HTTP 400 with `error` and `field`. The field is `body` for malformed JSON, a non-object payload or a request over 32 KiB.
