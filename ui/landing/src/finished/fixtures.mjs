export const finishedPage = {
  title: 'A mention of a calendar app in an article, for a fixed price',
  kind: 'Sponsored mention',
  price: '€260',
  price_hidden: false,
  finished_at: '2027-01-10T09:00:00Z',
  sides: [
    { name: 'Tidewater', website: 'https://tidewater.example', gave: ['€260, paid straight to the other side.'], comment: 'Eleven people signed up in the first week.' },
    { name: 'The Lock Keeper', website: 'https://lockkeeper.example', gave: ['A mention in an article, marked “Advertising”.'], comment: 'They paid the day after it went up.' },
  ],
  proof: [
    { at: '2027-01-03T08:00:00Z', text: 'Both sides agreed to the same terms.' },
    { at: '2027-01-05T08:00:00Z', text: 'Allagio opened the article and found the mention and its label.', url: 'https://lockkeeper.example/slow-mornings' },
    { at: '2027-01-10T09:00:00Z', text: 'The Lock Keeper confirmed that the money arrived.' },
  ],
}

export const publishedDeal = {
  ...finishedPage,
  slug: 'tidewater-and-the-lock-keeper',
  url: 'https://allagio.dev/deals/tidewater-and-the-lock-keeper',
  published_at: '2027-01-12T09:00:00Z',
  last_looks: [{ obligation: 'mention', there: true, at: '2027-01-20T08:00:00Z', text: 'The mention was still there when Allagio last looked.' }],
}

const [maker, publisher] = finishedPage.sides

export const pageToDecide = {
  state: 'form',
  page: { ...finishedPage, sides: [{ ...maker, name: '', website: '', comment: '' }, publisher] },
  page_hash: 'sha256:first',
  yours: { name: '', website: '', comment: '', hide_price: false },
  you: 0,
  finished: true,
  paid: ['€260', ''],
  payees: [1],
  they_hide_price: false,
}

export const pageInState = (state, more = {}) => ({
  ...pageToDecide,
  state,
  page: finishedPage,
  yours: { name: maker.name, website: maker.website, comment: maker.comment, hide_price: false },
  ...more,
})
