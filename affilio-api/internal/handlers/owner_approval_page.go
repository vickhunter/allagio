package handlers

// ownerApprovalPage is the browser document for GET /owner/approve/<id>.
// It carries no deal, listing, or session data. The script reads those from
// the JSON contract on the same path.
func ownerApprovalPage() string {
	return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Approval · Allagio</title>
<link rel="stylesheet" href="/assets/workspace.css">
<style>
  [data-approval]{overflow-wrap:anywhere}
  [data-approval] .actions{align-items:center}
  [data-approval] button,[data-approval] .button{min-height:44px}
</style>
</head>
<body class="workspace">
<a class="skip" href="#main">Skip to content</a>
<div class="work-area" style="margin-left:0">
<header class="topbar"><a class="brand" href="/owner">Allagio<span class="brand-dot">↗</span></a><a href="/owner/deals">Deals</a></header>
<main id="main" data-approval aria-busy="true">
<section class="card" aria-hidden="true"><div class="skeleton sk-h"></div><div class="skeleton sk-l"></div><div class="skeleton sk-l"></div><div class="skeleton sk-v"></div></section>
</main>
</div>
<script type="module" src="/assets/approve.mjs"></script>
</body>
</html>`
}
