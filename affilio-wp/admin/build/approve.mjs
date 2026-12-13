// One-tap owner approval. The page fetches the D-203 JSON contract and draws it
// with the workspace tokens. Opening the page does not decide.

export function escapeHTML(value) {
  return String(value ?? '').replace(/[&<>"']/g, (ch) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[ch]))
}

export function skeletonHTML() {
  return `<section class="card" aria-hidden="true"><div class="skeleton sk-h"></div><div class="skeleton sk-l"></div><div class="skeleton sk-l"></div><div class="skeleton sk-v"></div></section>`
}

function asObject(value) {
  if (value && typeof value === 'object') return value
  if (typeof value === 'string' && value.startsWith('{')) {
    try { return JSON.parse(value) } catch { return null }
  }
  return null
}

export function moneyLines(terms, parties) {
  const found = []
  const seen = new Set()
  const walk = (node) => {
    if (!node || typeof node !== 'object') return
    if (Array.isArray(node)) {
      node.forEach(walk)
      return
    }
    if (node.amount_minor != null && node.currency) {
      const minor = Number(node.amount_minor)
      const currency = String(node.currency)
      const key = `${minor}:${currency}`
      if (Number.isFinite(minor) && /^[A-Z]{3}$/.test(currency) && !seen.has(key)) {
        seen.add(key)
        found.push(`${(minor / 100).toFixed(2)} ${currency}`)
      }
    }
    Object.values(node).forEach(walk)
  }
  walk(asObject(terms))
  for (const party of parties || []) walk(asObject(party?.terms))
  return found
}

function people(parties) {
  const rows = (parties || []).filter((party) => party && (party.name || party.role))
  if (!rows.length) return '<p>The parties are not named on this approval.</p>'
  return `<ul class="task-list">${rows.map((party) => {
    const share = party.terms && party.terms.percent != null ? ` · ${escapeHTML(party.terms.percent)}%` : ''
    const waiting = party.waiting ? ' · waiting for you' : ''
    return `<li>${escapeHTML(party.name || party.role)} · ${escapeHTML(party.role || 'party')}${share}${waiting}</li>`
  }).join('')}</ul>`
}

function whatLine(data) {
  const action = data.action || {}
  if (data.listing) {
    const kind = data.listing.kind === 'space' ? 'Space listing' : 'Offer listing'
    return `${kind} ${data.listing.id || ''} is waiting to be listed.`.trim()
  }
  if (data.deal) return `Deal ${data.deal.id || ''} is ${data.deal.state || 'waiting'}.`
  return action.label || 'A pending action'
}

function termsBlock(terms) {
  const doc = asObject(terms) || {}
  const parts = []
  if (doc.title) parts.push(`<p>${escapeHTML(doc.title)}</p>`)
  const label = doc.disclosure && doc.disclosure.label
  if (label) parts.push(`<p>Disclosure: ${escapeHTML(label)}</p>`)
  const obligations = Array.isArray(doc.obligations) ? doc.obligations : []
  if (obligations.length) {
    parts.push(`<ul class="task-list">${obligations.map((item) => {
      const action = item && item.action ? item.action : 'obligation'
      return `<li>${escapeHTML(action)}</li>`
    }).join('')}</ul>`)
  }
  if (!parts.length) parts.push('<p>No extra terms are stored.</p>')
  return parts.join('')
}

export function approvalWaiting(data) {
  const action = data.action || {}
  const label = action.label || 'Approve pending action'
  const money = moneyLines(data.terms, data.parties)
  const moneyText = money.length ? money.join(', ') : 'No payment is attached.'
  return `<section class="card" data-approval-card data-state="waiting">
    <span class="eyebrow">TEST MODE</span>
    <h1>${escapeHTML(label)}</h1>
    <p><span class="pill test">Test mode. No money moves.</span></p>
    <h2>Who</h2>
    ${people(data.parties)}
    <h2>What</h2>
    <p>${escapeHTML(whatLine(data))}</p>
    <h2>Terms</h2>
    ${termsBlock(data.terms)}
    <h2>Money</h2>
    <p data-money>${escapeHTML(moneyText)}</p>
    <p class="caption">Test mode. No money moves.</p>
    <div class="actions">
      <button type="button" data-primary-action data-approve autofocus>Approve</button>
      <button type="button" class="secondary" data-deny>Deny</button>
    </div>
    <p class="caption">Press Enter or A to approve. Press D to deny.</p>
  </section>`
}

export function nextStep(data, decision) {
  const kind = data.action && data.action.kind
  const listing = Boolean(data.listing)
  if (decision === 'approved') {
    if (listing) return 'Your agent sees this on its next check. The listing can be found.'
    if (kind === 'revoke' || kind === 'share' || kind === 'settle') return 'Your agent sees this on its next check. The request goes through.'
    return 'Your agent sees this on its next check. The deal continues.'
  }
  if (listing) return 'Your agent sees this on its next check. The listing stays unlisted.'
  if (kind === 'revoke' || kind === 'share' || kind === 'settle') return 'Your agent sees this on its next check. The deal goes back, and the request does not happen.'
  return 'Your agent sees this on its next check. The deal is declined.'
}

export function approvalDone(data, decision) {
  const label = (data.action && data.action.label) || 'this action'
  const title = decision === 'approved' ? 'Approved' : 'Denied'
  const verb = decision === 'approved' ? 'approved' : 'denied'
  return `<section class="card" data-approval-card data-state="${decision}">
    <span class="eyebrow">TEST MODE</span>
    <h1>${title}</h1>
    <p>You ${verb} “${escapeHTML(label)}”.</p>
    <p data-next>${escapeHTML(nextStep(data, decision))}</p>
    <p><span class="pill test">Test mode. No money moves.</span></p>
    <p><a class="button" data-primary-action href="/owner/deals">Open your deals</a></p>
  </section>`
}

export function approvalProblem(status, returnPath) {
  const back = '<p><a class="button" data-primary-action href="/owner/deals">Open your deals</a></p>'
  const fresh = '<p>Ask your agent for a fresh link.</p>'
  if (status === 401) {
    const path = returnPath && returnPath.startsWith('/owner/approve/esc_') ? returnPath : '/owner'
    const href = '/auth/login?return_to=' + encodeURIComponent(path)
    return `<section class="card" data-approval-card data-state="sign-in">
      <h1>Sign in to decide this</h1>
      <p>This approval is waiting for the owner.</p>
      <p><a class="button" data-primary-action data-sign-in href="${escapeHTML(href)}">Sign in</a></p>
    </section>`
  }
  if (status === 403) {
    return `<section class="card" data-approval-card data-state="forbidden">
      <h1>This approval is for a different owner</h1>
      <p>Sign in with the owner this link was sent to.</p>
      ${back}
    </section>`
  }
  if (status === 409) {
    return `<section class="card" data-approval-card data-state="expired">
      <h1>This listing has expired</h1>
      ${fresh}
      ${back}
    </section>`
  }
  return `<section class="card" data-approval-card data-state="missing">
    <h1>This approval is unknown or already decided</h1>
    ${fresh}
    ${back}
  </section>`
}

export function mountApproval(root, { fetchImpl, path, returnPath } = {}) {
  const fetchJSON = fetchImpl || globalThis.fetch.bind(globalThis)
  const here = path || (globalThis.location && globalThis.location.pathname) || ''
  const back = returnPath || here
  let pending = false
  let current = null

  const paint = (html) => {
    root.innerHTML = html
    root.setAttribute('aria-busy', 'false')
    const focus = root.querySelector('[data-approve], [data-sign-in], h1')
    if (focus && focus.focus) focus.focus()
  }

  const showProblem = (status) => paint(approvalProblem(status, back))

  async function load() {
    root.setAttribute('aria-busy', 'true')
    root.innerHTML = skeletonHTML()
    let response
    try {
      response = await fetchJSON(here, {
        headers: { Accept: 'application/json' },
        credentials: 'same-origin',
      })
    } catch {
      showProblem(404)
      return
    }
    if (!response.ok) {
      showProblem(response.status)
      return
    }
    current = await response.json()
    paint(approvalWaiting(current))
    root.querySelector('[data-approve]')?.addEventListener('click', () => decide('approved'))
    root.querySelector('[data-deny]')?.addEventListener('click', () => decide('denied'))
  }

  async function decide(decision) {
    if (pending || !current) return
    const url = decision === 'approved' ? current.approve_url : current.deny_url
    if (!url) return
    pending = true
    root.querySelectorAll('button').forEach((button) => { button.disabled = true })
    let response
    try {
      response = await fetchJSON(url, {
        method: 'POST',
        credentials: 'same-origin',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': current.csrf || '',
        },
        body: '{}',
      })
    } catch {
      pending = false
      showProblem(404)
      return
    }
    if (!response.ok) {
      pending = false
      showProblem(response.status)
      return
    }
    paint(approvalDone(current, decision))
  }

  root.ownerDocument?.addEventListener('keydown', (event) => {
    if (event.metaKey || event.ctrlKey || event.altKey || pending) return
    const tag = event.target && event.target.tagName
    if (tag === 'INPUT' || tag === 'TEXTAREA' || event.target?.isContentEditable) return
    const key = event.key
    if (key === 'd' || key === 'D') {
      const deny = root.querySelector('[data-deny]')
      if (!deny || deny.disabled) return
      event.preventDefault()
      deny.click()
      return
    }
    const onButton = tag === 'BUTTON' || tag === 'A'
    if ((key === 'a' || key === 'A' || (key === 'Enter' && !onButton))) {
      const approve = root.querySelector('[data-approve]')
      if (!approve || approve.disabled) return
      event.preventDefault()
      approve.click()
    }
  })

  return load()
}

function autostart() {
  const root = globalThis.document?.querySelector?.('[data-approval]')
  if (!root || root.dataset.booted) return
  root.dataset.booted = '1'
  mountApproval(root)
}

autostart()
