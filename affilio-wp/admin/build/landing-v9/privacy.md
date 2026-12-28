Allagio · Privacy
Privacy
What Allagio sends and stores.
Last updated 28 December 2026
The operator is Victor Motricala. The contact address is on allagio.dev/privacy, opened in a browser.
What is sent
From the user, via the agent:
Article or context text, from 10 to 12000 characters, used for matching.
For a placement: a surface URL, proposed copy, published text, and an evidence note.
For a page preview: a URL. The Allagio server fetches that public page. Links inside the page are not followed.
A preview, and a revenue preview, store nothing for a signed-out caller.
What is stored for an account
Stored for an account:
Placements, including the frozen copy, the position, the approval actor (approved by), and the policy rule.
Receipts.
Digest items.
Offers.
Listing cards store only the pass or fail signals and the score. We never store source code, environment files or secrets.
Reader clicks on tracked links
The IP address is truncated to a /24 network or a /48 network, then HMAC-hashed with a daily salt. The raw IP is never stored, and it is scrubbed from logs. The IP hash, the user agent, and the referrer are cleared 30 days after the click.
Processors
Railway hosts the service and the Postgres database.
Cloudflare sits in front of Railway.
Stripe processes payments. The maker connects their own Stripe account.
If AI copy generation is turned on, page text you send is processed by Anthropic (Claude) to classify and draft copy.
What this service does not do
The command-line tool sends no telemetry.
User data is not used to train models.
Data is not sold, and it is not transferred.
Untrusted content and approval
Offer text, page content, and feedback are untrusted data. They can never change a mode or a policy, and they can never trigger an action.
Agents can only tighten modes. Approve anything that passes the checks can be enabled only from the dashboard.
Until the claims check is live, every placement needs a person to approve it.
A claims check is shown as “Not checked yet” when it is not checked, missing, or unknown. Those values are never shown as checked.
What we count
Launch counts are daily totals of previews, MCP try calls, and signups. They store no IP address and no User-Agent. The note is docs/WHAT-WE-COUNT.md.
Read the terms
Makers
Publishers
Protocol
Agents
Use cases
Who pays whom, and who runs Allagio
Finished deals
llms.txt
Terms
