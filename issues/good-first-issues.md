# Good first issues

Drafts only. These are not open on GitHub. Each one is a small change in this tree.

## 1. Match the How it works commission sentence to the rest of the homepage

**Context.** Step 1 in `ui/landing/src/home/HowItWorks.tsx` says “a commission of …”. The editorial homepage says “for example”.

**Files.** `ui/landing/src/home/HowItWorks.tsx`.

**Acceptance.** The step uses “for example”, the landing copy lint passes, and the homepage title test still passes.

## 2. Settle the agent-facts wording check

**Context.** `ui/landing/src/agents/facts.test.mjs` rejects `marketplace` and `listed` in the public agent docs. `ui/landing/public/llms.txt` still contains those words, so the test fails.

**Files.** `ui/landing/public/llms.txt`, `ui/landing/src/agents/facts.test.mjs`, and the stamped twin in `affilio-wp/admin/build/landing-v9/llms.txt` if the source changes.

**Acceptance.** `node --test src/agents/facts.test.mjs` passes, and the cold-agent doc twin tests still pass.

## 3. Point the default public origin at allagio.dev

**Context.** The README names `https://allagio.dev` as the live host. `config.DefaultPublicBaseURL` is still `https://offer-rails.onrender.com`, and empty `PUBLIC_BASE_URL` expands document links to that host.

**Files.** `affilio-api/internal/config/public_base.go`, and the handler tests that expect the Render host when the base URL is empty.

**Acceptance.** An empty base expands to `https://allagio.dev`. Schema `$id` values stay on `orp.SchemaIDHost`. The handler tests that expand `{{PUBLIC_BASE_URL}}` expect the new origin.

## 4. Set Content-Length on preview images

**Context.** `GET /api/preview/img` writes the body without a length. Go then chunk-encodes a body larger than its 2048-byte buffer. Jack’s avatar is under that size. The Fable avatar and the video poster are not.

**Files.** `affilio-api/internal/handlers/preview_image.go` and `preview_x_test.go`.

**Acceptance.** A JPEG larger than 2048 bytes is returned with `Content-Length` equal to the body, including the cached second hit. The image content type stays `image/jpeg`.

## 5. Show Allagio in the WordPress plugin header

**Context.** `affilio-wp/affilio.php` still says `Plugin Name: Offer Rails`. The product name is Allagio. The text domain and PHP file names stay `affilio`.

**Files.** `affilio-wp/affilio.php`. Search tests for the header string before changing it.

**Acceptance.** The plugin header name and author say Allagio. The text domain is unchanged. Landing pages still do not contain the string `Offer Rails`.

## 6. Read surface status from one registry

**Context.** `ui/landing/src/surfaces.mjs` hardcodes adapter and end-to-end flags, with a note to read them from a registry when one exists. Every surface stays “In testing” because both flags are false.

**Files.** `ui/landing/src/surfaces.mjs`, and a small registry module next to it if that is the right home.

**Acceptance.** The landing still lists the same surfaces. A surface is “Verified end to end” only when both checks are true. A test covers one verified row and one in-testing row.

## 7. Stop saying the protocol license is planned

**Context.** The generated protocol catalog sets `"license": "Apache-2.0 planned"`. `docs/protocol/LICENSE` is already Apache-2.0.

**Files.** `ui/landing/scripts/build-orp-docs.mjs` and the generated catalog it writes.

**Acceptance.** Regenerating the catalog sets the license to Apache-2.0. The protocol page no longer says the license is planned.

## 8. Document the dashboard screenshot folder

**Context.** `ui/dashboard/README.md` tells a newcomer to write screenshots under `/workspace/builds/offer-rails/proof/`, which is a machine path, not a folder in this repo.

**Files.** `ui/dashboard/README.md`.

**Acceptance.** The README says where the dashboard tests write screenshots on a normal checkout, or that those paths are local artifacts and are not committed.

## 9. Cover a non-feed Victor post that should stay unmatched

**Context.** `joinedOffer` returns no offer for a Victor URL that is not in the curated map and does not clear the relevance floor. The map test covers the five feed URLs. A short extra case for one more unmatched Victor post would lock that rule.

**Files.** `affilio-api/internal/handlers/preview_map_test.go`.

**Acceptance.** The test pastes a Victor URL that is not one of the five feed posts, the page text does not match a joined program, and the offer is null.
