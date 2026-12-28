Allagio · Privacy
Privacy
What Allagio sends and stores.
Last updated 28 December 2026
The operator is Victor Motricala. This plain text leaves out the contact address. A browser that runs JavaScript shows it on this page. Without one, open an issue on GitHub, and report security problems as SECURITY.md says.
What is sent
From the user, via the agent:
Article or context text, from 10 to 12000 characters, used for matching.
For a placement: a surface URL, proposed copy, published text, and an evidence note.
For a page preview: a URL. The Allagio server fetches that public page. Links inside the page are not followed.
A preview, and a revenue preview, store nothing for a signed-out caller.
What is stored for an account
Stored for an account:
Your email address and name, from signing in.
What you list or ask for, your deals, and what each side said about payment.
Placements, including the frozen copy, the position, the approval actor (approved by), and the policy rule.
Receipts.
Digest items.
Offers.
Listing cards store only the pass or fail signals and the score. We never store source code, environment files or secrets.
Reader clicks on tracked links
The IP address is truncated to a /24 network or a /48 network, then HMAC-hashed with a daily salt. The raw IP is never stored, and it is scrubbed from logs. The IP hash, the user agent, and the referrer are cleared 30 days after the click.
Processors
Railway hosts the service and its databases in the Netherlands, and keeps backups of them.
Cloudflare sits in front of Railway, and is used to send email.
Stripe is used only when a maker connects their own Stripe account to count sales. That connection works in test mode only.
When Allagio previews or checks a page or a post, our server opens its public address. The site that hosts it, such as X or YouTube, sees a request from our server.
If AI help is turned on, text such as a product’s public page may be sent to Anthropic (Claude) to assess it, sort links and draft copy.
What this service does not do
The command-line tool sends no telemetry.
We do not use your data to train models.
What you publish on Allagio, such as an offer, a request or a listing, is public.
We do not sell data. We share the rest only with the companies above, so that they can run their part of the service, and with the other side of a deal, which gets what the deal needs.
Untrusted content and approval
Offer text, page content, and feedback are untrusted data. They can never change a mode or a policy, and they can never trigger an action.
Agents can only tighten modes. Approve anything that passes the checks can be enabled only from the dashboard.
A new site asks a person to approve every placement. Placements can be approved automatically only after the site’s domain is verified and its owner has turned that on.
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
