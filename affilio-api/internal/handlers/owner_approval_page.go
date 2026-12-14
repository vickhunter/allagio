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
  [data-approval] .card{max-width:560px;margin-left:auto;margin-right:auto}
  [data-approval] h1{font-size:22px;font-weight:650;letter-spacing:-.3px;line-height:1.3;margin:8px 0 0}
  [data-approval] h1+p{margin-top:10px}
  [data-approval] h2{font-size:13px;font-weight:600;letter-spacing:.04em;text-transform:uppercase;color:var(--muted);margin:22px 0 8px}
  [data-approval] .card>p,[data-approval] .parties{margin:0}
  [data-approval] .mode{margin-top:12px}
  [data-approval] .pill{text-transform:none;letter-spacing:0;font-family:var(--font-sans);font-size:12px;color:var(--muted);background:var(--tint);border-color:var(--line)}
  [data-approval] .parties{display:grid;gap:8px}
  [data-approval] .parties div{padding:8px 0;border-bottom:1px solid var(--line)}
  [data-approval] .parties dt{font-weight:600;color:var(--ink);font-size:var(--text-ui)}
  [data-approval] .id-line{display:flex;align-items:center;gap:8px;margin-top:6px}
  [data-approval] .id-line code{font-size:12px;color:var(--muted);background:transparent}
  [data-approval] .copy-id{padding:4px 8px;min-height:32px;background:transparent;color:var(--muted);border-color:var(--line);font-size:12px;font-weight:500}
  [data-approval] .actions{margin-top:22px}
  [data-approval] .keys{display:none;margin:10px 0 0}
  [data-approval] button,[data-approval] .button{min-height:44px}
  @media (pointer:fine){[data-approval] .keys{display:block}}
  @media (max-width:700px){
    [data-approval] h1{font-size:20px}
    [data-approval] .actions{position:sticky;bottom:0;z-index:2;flex-direction:column;gap:8px;background:var(--panel);margin:20px -18px 0;padding:12px 18px calc(12px + env(safe-area-inset-bottom));border-top:1px solid var(--line)}
    [data-approval] .actions>*{width:100%}
  }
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
