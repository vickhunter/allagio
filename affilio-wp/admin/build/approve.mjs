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

function roleWord(role) {
  if (role === 'offerer') return 'maker'
  if (role === 'acceptor' || role === 'publisher') return 'publisher'
  return role || 'party'
}

function namedParties(parties) {
  return (parties || []).filter((party) => party && (party.name || party.role))
}

function partyPhrase(party) {
  const name = party.name || roleWord(party.role)
  const role = roleWord(party.role)
  const who = party.waiting ? `${name} (you)` : `${name} (${role})`
  const percent = party.terms && party.terms.percent
  if (percent != null && percent !== '') {
    const verb = party.role === 'offerer' ? 'keeps' : 'gets'
    return `${who} ${verb} ${percent}%`
  }
  return `${who} is the ${role}`
}

function people(parties) {
  const rows = namedParties(parties)
  if (!rows.length) return '<p>The parties are not named on this approval.</p>'
  return `<dl class="parties">${rows.map((party) => `<div><dt>${escapeHTML(partyPhrase(party))}</dt></div>`).join('')}</dl>`
}

function youAndOther(parties) {
  const rows = namedParties(parties)
  const you = rows.find((party) => party.waiting) || rows[0]
  const other = rows.find((party) => party !== you)
  return {
    you: you ? (you.name || roleWord(you.role)) : 'You',
    other: other ? (other.name || roleWord(other.role)) : '',
  }
}

export function approvalSentence(data) {
  const action = data.action || {}
  const { you, other } = youAndOther(data.parties)
  if (data.listing) {
    const what = data.listing.kind === 'space' ? 'space' : 'offer'
    return `${you} wants to list this ${what}`
  }
  if (action.kind === 'accept' && other) return `${you} wants to accept ${other}'s deal`
  if (action.kind === 'share') return other ? `${you} wants to share an obligation with ${other}` : `${you} wants to share an obligation`
  if (action.kind === 'settle') return other ? `${you} wants to settle a payment with ${other}` : `${you} wants to settle a payment`
  if (action.kind === 'revoke' && action.scope === 'obligation') {
    return other ? `${you} wants to revoke an obligation on the deal with ${other}` : `${you} wants to revoke an obligation`
  }
  if (action.kind === 'revoke') return other ? `${you} wants to revoke the deal with ${other}` : `${you} wants to revoke this deal`
  return action.label || 'This needs your OK'
}

function recordID(data) {
  if (data.listing && data.listing.id) return data.listing.id
  if (data.deal && data.deal.id) return data.deal.id
  return ''
}

function idLine(id) {
  if (!id) return ''
  return `<p class="id-line"><code>${escapeHTML(id)}</code><button type="button" class="copy-id" data-copy="${escapeHTML(id)}">Copy</button></p>`
}

function termsBlock(terms) {
  const doc = asObject(terms) || {}
  const parts = []
  const label = doc.disclosure && doc.disclosure.label
  if (label) parts.push(`The disclosure says “${label}.”`)
  if (doc.starts) parts.push(`Starts ${doc.starts}.`)
  if (doc.ends) parts.push(`Ends ${doc.ends}.`)
  const categories = Array.isArray(doc.categories) ? doc.categories.filter(Boolean) : []
  if (categories.length) parts.push(`Topics: ${categories.join(', ')}.`)
  const actions = {
    place: 'Includes a placement.',
    post: 'Includes a post.',
    click: 'Clicks are part of the terms.',
  }
  for (const item of Array.isArray(doc.obligations) ? doc.obligations : []) {
    const sentence = actions[item && item.action]
    if (sentence && !parts.includes(sentence)) parts.push(sentence)
  }
  if (!parts.length) return '<p>Standard terms, nothing extra.</p>'
  return parts.map((part) => `<p>${escapeHTML(part)}</p>`).join('')
}

function modeChip() {
  return '<p class="mode"><span class="pill">Test mode</span></p>'
}

function actions(inner) {
  return `<div class="actions">${inner}</div>`
}

export function approvalWaiting(data) {
  const action = data.action || {}
  const label = action.label || 'Approval'
  const money = moneyLines(data.terms, data.parties)
  const moneyText = money.length ? money.join(', ') : 'No payment is attached.'
  return `<section class="card" data-approval-card data-state="waiting">
    <p class="eyebrow">${escapeHTML(label)}</p>
    <h1>${escapeHTML(approvalSentence(data))}</h1>
    ${modeChip()}
    <h2>Who</h2>
    ${people(data.parties)}
    <h2>What</h2>
    <p>Waiting for your OK</p>
    ${idLine(recordID(data))}
    <h2>Terms</h2>
    ${termsBlock(data.terms)}
    <h2>Money</h2>
    <p data-money>${escapeHTML(moneyText)}</p>
    ${actions('<button type="button" data-primary-action data-approve autofocus>Approve</button><button type="button" class="secondary" data-deny>Deny</button>')}
    <p class="keys">Press Enter or A to approve. Press D to deny.</p>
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
  const title = decision === 'approved' ? 'You approved this.' : 'You denied this.'
  const eyebrow = decision === 'approved' ? 'Approved' : 'Denied'
  return `<section class="card" data-approval-card data-state="${decision}">
    <p class="eyebrow">${eyebrow}</p>
    <h1>${title}</h1>
    <p data-next>${escapeHTML(nextStep(data, decision))}</p>
    ${modeChip()}
    ${actions('<a class="button" data-primary-action href="/owner/deals">Open your deals</a>')}
  </section>`
}

export function approvalProblem(status, returnPath) {
  const back = actions('<a class="button" data-primary-action href="/owner/deals">Open your deals</a>')
  const fresh = '<p>Ask your agent for a fresh link.</p>'
  const chip = modeChip()
  if (status === 401) {
    const path = returnPath && returnPath.startsWith('/owner/approve/esc_') ? returnPath : '/owner'
    const href = '/auth/login?return_to=' + encodeURIComponent(path)
    return `<section class="card" data-approval-card data-state="sign-in">
      <p class="eyebrow">Approval</p>
      <h1>Sign in to decide this</h1>
      <p>This approval is waiting for the owner.</p>
      ${chip}
      ${actions(`<a class="button" data-primary-action data-sign-in href="${escapeHTML(href)}">Sign in</a>`)}
    </section>`
  }
  if (status === 403) {
    return `<section class="card" data-approval-card data-state="forbidden">
      <p class="eyebrow">Approval</p>
      <h1>This approval is for a different owner</h1>
      <p>Sign in with the owner this link was sent to.</p>
      ${chip}
      ${back}
    </section>`
  }
  if (status === 409) {
    return `<section class="card" data-approval-card data-state="expired">
      <p class="eyebrow">Approval</p>
      <h1>This listing has expired</h1>
      ${fresh}
      ${chip}
      ${back}
    </section>`
  }
  return `<section class="card" data-approval-card data-state="missing">
    <p class="eyebrow">Approval</p>
    <h1>This approval is unknown or already decided</h1>
    ${fresh}
    ${chip}
    ${back}
  </section>`
}

function bindCopy(root) {
  root.querySelectorAll('[data-copy]').forEach((button) => {
    button.addEventListener('click', () => {
      const id = button.getAttribute('data-copy') || ''
      const write = globalThis.navigator?.clipboard?.writeText
      if (write) write.call(globalThis.navigator.clipboard, id).catch(() => {})
    })
  })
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
    bindCopy(root)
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
