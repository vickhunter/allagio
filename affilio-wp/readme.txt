=== Allagio ===
Contributors: affilio
Tags: affiliate links, disclosure, sponsored, writing assistant, monetization
Requires at least: 6.2
Tested up to: 7.2
Requires PHP: 7.4
Stable tag: 0.2.0
License: GPLv2 or later
License URI: https://www.gnu.org/licenses/gpl-2.0.html

Write honest posts, fix old ones, and earn from the products you recommend. You approve every change.

== Description ==

= Improve the posts you already have =

Allagio reads your posts inside WordPress and shows what to fix:

* paid links that are not marked as sponsored
* posts that do not tell readers about a paid relationship
* prices nobody has checked for 90 days
* partners you mention without your own link

You see the text before and after each change. Every change can be undone in one step, and the post returns to its earlier text. This part works without an account and sends nothing out of your site.

= Write with your own experience =

Tell Allagio the topic, what you know first-hand, and the pages to use as sources. It asks a few questions, proposes an outline you can edit, then writes a draft.

* A review or comparison needs your own experience, or it says plainly that you have not tested the product.
* Each price and claim is compared with your notes and sources. What cannot be confirmed is listed for you to check.
* The result is always a draft. Only a person can publish it.

Writing uses the AI provider you connect to WordPress in Settings, Connectors. It needs WordPress 7.0 or later.

= Work with your own AI agent =

Agents that support the WordPress Abilities API can check posts and propose changes. For each agent and each kind of change you choose: ask me, agent decides, or never. Give each agent its own application password, so that you can tell them apart. "Ask me" always waits for a person.

= Templates =

Five block patterns: hands-on review, honest comparison, tutorial with one sponsor, what I use, and work with me.

= Find deals =

If you connect Allagio, it can also look for offers that fit your posts. This is optional.

You can also list your blog, so that sponsors can find it. The plugin shows what others will see, and sends nothing until you press the button. You can take the listing down in the same place.

== External services ==

This plugin can use three kinds of outside service. None is contacted until you use the feature.

1. Allagio (https://allagio.dev). Used only after an administrator presses Connect in Allagio, Settings. It then receives your site address, and the title, address and text of your published posts, to find offers that fit. A draft is sent only if you analyze it from the editor. If you choose to list your blog, it also receives the name, subjects, language and audience range you enter, and shows them to people and agents looking for a place for a mention. Your address is shown only to a partner in an active deal. When a reader follows an Allagio link, it receives the link id and a daily code made from a shortened IP address, to count the visit. Terms: https://allagio.dev/terms Privacy: https://allagio.dev/privacy
2. The AI provider you chose in Settings, Connectors. Used only when you press a button on the Write screen. It receives the topic, your notes and answers, the text of your sources and, if you ask for it, parts of your last two published posts. Its own terms apply.
3. The web pages you enter as sources on the Write screen. Your site downloads them, so they see your server's address.

== Frequently Asked Questions ==

= Does it publish posts for me? =

No. It prepares drafts and suggests changes. A person publishes.

= Can I create posts in bulk? =

No. Search engines treat many pages made without added value as spam. Allagio stops at five drafts waiting for review.

= What happens if I remove the plugin? =

Your posts stay as they are. When you deactivate the plugin, Allagio links in your posts point straight to the seller's page, so they keep working without Allagio. Clicks on them are not counted while the plugin is off, so sales from paid placements may not be credited to you. A link whose seller page is not saved on your site points at the service instead. If you activate the plugin again, the links return to your own address.

If you also delete the plugin, WordPress removes its settings, history of changes and scheduled jobs from your database. Your post texts are not changed. The connection to Allagio stays, so that a new installation finds your account and placements again. To remove its keys too, choose "Also remove the connection to Allagio" in Settings first.

If you listed your blog, it stays listed. Take it down in Settings before you remove the plugin, or later in your Allagio account.

= Can I try it on a local copy of my site? =

Yes. Improve posts, Write and the templates work there. Connect is refused for an address that is not public, such as localhost, so that test posts do not reach allagio.dev. Developers can set their own service address in Settings.

= Does it replace my affiliate links? =

No. It never replaces a link of yours with another one.

== Changelog ==

= 0.2.0 =
* New: Improve posts. It finds unmarked paid links, missing disclosures, old prices, and partners you mention without your link. Each change is shown first and can be undone.
* New: Write. Questions, an outline, then a draft with its claims compared with your sources.
* New: your own AI agent can check posts and propose changes, within the permissions you set for each agent.
* New: five block patterns.
* New: you can list your blog on Allagio, so that sponsors can find it. It is off until you ask for it.
* Connecting no longer needs an address. Connect uses allagio.dev unless you set another service, and nothing is sent before you press it.
* Links placed by Allagio point to the seller's page after the plugin is deactivated, and return when it is activated again.
* Fixed: the setup, marketplace, earnings, analytics and distribution screens load again. They stayed empty since the menu was renamed in 0.1.32.
* Deleting the plugin removes its settings, history and scheduled jobs. The connection keys are removed too if you choose so in Settings.
* A site with a local address cannot connect to allagio.dev.
* Sponsored cards and the links marked by Improve posts carry rel="sponsored nofollow", and card labels follow the language of the post.
* The distribution screen and all error messages follow your WordPress language.
* The setup screen says how many published posts will be sent before you connect.
* The plugin is named Allagio on every screen. Menu addresses, the affilio/v1 REST namespace, and saved option names stay the same.

= 0.1.33 =
* The plugin header and this readme name the license: GPLv2 or later, with the GNU license page.
* Translations use the text domain affilio-wp, the same as the plugin folder. The Italian catalog file is affilio-wp-it_IT. The REST address affilio/v1 and saved option names stay affilio.

= 0.1.32 =
* The plugin name in WordPress is Offer Rails. The folder, text domain, and update slug stay affilio.
* Admin screens say Offer Rails in English and Italian. Menu slugs and the affilio/v1 REST namespace stay affilio.

= 0.1.31 =
* The Dashboard scan can run again after the first analysis. Each request processes one batch in the plugin, and the browser repeats it until the scan is done, even when WP-Cron does not run. Progress stays on the status line, and the button stays "Scan All Posts".
* A failed scan, a scan that is still running after two minutes, or a response that is not JSON shows an error and a way to send the scan form. A scan that is already running keeps polling.

= 0.1.30 =
* The Dashboard scan stays on the page. It shows analysis in progress, then analysis complete. Without JavaScript the same button still submits the scan form.
* That scan button is at least 44px tall at every width.

= 0.1.29 =
* The daily visitor hash uses the UTC date. The plugin does not offer a filter that can replace that date.
* /go/ rewrite rules are registered only after WordPress has loaded its rewrite API.

= 0.1.28 =
* An editor insert stores the site /go/ link for the recommendation, so a click is recorded before the browser opens the merchant URL. The link keeps rel="nofollow sponsored". An Italian post still gets one Italian disclosure, with no reason or score in the post.
* A placement confirm that is not a success stays pending, stores the error, and retries on the five-minute sync and on the next admin load. A 403 from a missing plugin key and a 5xx both wait for that retry.
* Creating a placement retries once when the first POST is unreachable or returns 503.

= 0.1.27 =
* The disconnected Affilio Dashboard card is drawn by the dashboard script. The server sends that same card only inside noscript, for a browser with JavaScript off.
* Settings loads the admin stylesheet, so the connection status keeps its spacing.
* "Key saved (…)" can be translated. Italian (it_IT) uses "Chiave salvata (…)".

= 0.1.26 =
* POST /wp-json/affilio/v1/insert is removed. The dashboard inserts a generated recommendation through the editor route and does not send HTML to be written into the post.
* The editor insert ignores a caller html field. An Italian post (`it_IT`) gets the approved Italian disclosure. Other locales get the English disclosure. Block content stores that disclosure as a paragraph block.

= 0.1.25 =
* The "Vedi il prodotto" link is an inline-block at least 44px tall, so it is a tap target on a 390px-wide screen.

= 0.1.24 =
* The five-minute box sync also checks published posts and pages whose content contains an Affilio box, even when that box is missing from the local index. A draft is not scanned. A placement revoked on the server is removed and acknowledged.

= 0.1.23 =
* If the five-minute box sync is not scheduled, the next load schedules it again. A second load does not add another event. A placement revoked on the server is removed from the post when that sync runs.
* A go-link redirect accepts an https address, or this site's own home URL. An http or javascript address is not used, including as a remembered fallback.
* Opening the scan page with ?affilio_scan_continue=1 does not submit the next batch and does not mint a nonce. The next batch runs only from the POST that created the job.

= 0.1.22 =
* Prepare and the publication receipt send the article's decoded WordPress title and post id.
* When a new box is removed because the receipt never reached the server, the plugin asks the server to put that placement back to pending. A failed call is retried on the next prepare, before another placement is created.
* An API URL that is only the site origin is saved and called as that origin plus /v1. A trailing slash is removed.

= 0.1.21 =
* A refused receipt returns the server status and the server reason. Connect stores plugin_key when the register response includes it.
* A second box on the same post is refused with "Keep one box on this post." A box added in that request is removed. An upgrade does not delete a box that was already in the post.

= 0.1.20 =
* An upgrade no longer fatals the front page. Go-link detection reads the request path before WordPress has built the query, and the version upgrade runs on init.
* Box sync is scheduled on activation and upgrade, and cleared on deactivation. A failed plugin acknowledgement is retried with backoff.
* Choosing "leave removed" settles as removed and sends the acknowledgement. `/go/<id>` without a trailing slash is not canonically cached. Publish matches the article URL or post id the API returns.

= 0.1.19 =
* An inserted box links to this site's `/go/<placement id>` with `rel="sponsored nofollow"` and the label "(link sponsorizzato)".
* Revoke, restore, and upgrade send a plugin acknowledgement only after the saved post is re-read. A second failed re-read sends `failed` and shows an admin notice.
* `/go/<placement id>` proxies the API with the site key and falls back when the API is down. Legacy `/v1/go/` links are rewritten only while the post is rendered.
* Settings stores a plugin key for box acknowledgements. The field renders empty, and an empty save keeps the saved key.

= 0.1.18 =
* Inserting or removing an Affilio block does not create a WordPress post revision. The revision skip runs last, so another plugin cannot turn revisions back on for that write.
* If a refused receipt cannot be rolled back, even after one retry, the admin sees that the box is live without a receipt.

= 0.1.14 =
* A post counts as already disclosed only when it matches the receipt rule: the approved disclosure, "commissione", or "link" within 60 characters of "affiliat".
* If publication is refused, the insert is removed and the admin sees the reason in Italian. That automatic revert does not tell the service the placement was removed.
* An insert is a paragraph block marked with the class `affilio-placement-<placement id>`. A disclosure the plugin adds uses `affilio-disclosure-<placement id>`.
* Placement list: "Rimuovi inserimento" asks you to confirm the post and the exact link, then removes that block. The notice says whether the service was told.
* WP-CLI: `wp affilio revert <post_id> [--placement=<id>] [--dry-run]`. The post is edited first. The command prints the post change and the API result separately, and exits 0 when the local revert succeeded.

== Removing an insertion ==

From the placement list, "Rimuovi inserimento" shows the post title and the link (anchor text and go URL). Annulla leaves the post alone. Rimuovi edits the post, then reports the removal. If the service is unreachable, the post stays reverted and the report is retried.

From WP-CLI, when it is loaded:

`wp affilio revert 42`
`wp affilio revert 42 --placement=<placement id>`
`wp affilio revert 42 --dry-run`

`--dry-run` prints the post change and does not call the API. A local revert exits 0 even when the API result is "API: non raggiungibile, riprovo più tardi". Nothing matched locally exits non-zero.

= 0.1.13 =
* A placement receipt accepts a disclosure already written in the post. The setting does not skip Affilio's disclosure unless that post text actually discloses.

= 0.1.12 =
* Distribution matches listed offers that have no payment provider, and explains an empty result in Italian.
* An article keeps a single disclosure. A post that already discloses, or the setting "I miei articoli contengono già una disclosure", adds none.
* An approved recommendation is inserted as a Gutenberg paragraph with an Italian tracked link.
* Opportunities, prepare, and publish require a connected publisher account.
