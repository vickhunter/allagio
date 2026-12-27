export const hero = {
  title: 'Earn from what you already publish.',
  lead: 'Your agent reads your post, looks for sponsors your readers would thank you for, and argues the price. You approve the exact words before anyone sees them.',
}

export const matching = {
  title: 'At most five offers. Sometimes none.',
  lead: 'Pick a post and see what an agent would bring back.',
  posts: [
    {
      id: 'invoices',
      title: 'How I chase late invoices',
      place: 'Blog article',
      offers: [
        { score: 71, name: 'Tidy Ledger', reason: 'Your post is about late invoices, and this app chases them.', pays: 'Offers €250 for a mention' },
        { score: 48, name: 'Paper Trail', reason: 'Your readers file their own taxes. The link to this post is looser.', pays: 'Offers 20% of each sale' },
      ],
    },
    {
      id: 'laptop',
      title: 'The laptop I travel with',
      place: 'Instagram post',
      offers: [{ score: 39, name: 'Quiet Calendar', reason: 'You mention planning calls on the road, once.', pays: 'Offers €90 for a post' }],
    },
    { id: 'padua', title: 'A weekend in Padua', place: 'Newsletter', offers: [] },
  ],
}

export const control = {
  title: 'It stays your page',
  items: [
    { name: 'Your words', detail: 'What you approve is what appears, word for word. An approval you never use runs out after 7 days.' },
    { name: 'Your price', detail: 'The other side never sees the lowest price you would take.' },
    { name: 'Your readers', detail: 'Every paid mention says that it is paid. No one gets your subscriber list.' },
    { name: 'Your drafts', detail: 'Email addresses, phone numbers and handles are taken out before a draft is matched.' },
    { name: 'Your other partners', detail: 'Links you already earn from are never replaced unless you approve it.' },
    { name: 'Your old links', detail: 'When a deal ends, its link still opens the page. It just stops counting.' },
  ],
}

export const payment = {
  title: 'How the money reaches you',
  steps: [
    { name: 'You publish', detail: 'The mention, with the words you approved.' },
    { name: 'Allagio looks', detail: 'It opens the page and checks the mention and the label.' },
    { name: 'You are owed', detail: 'The record shows the price both agents agreed.' },
    { name: 'They pay you', detail: 'Directly, with a service you both use. Allagio never holds it and takes 0%.' },
    { name: 'You say it arrived', detail: 'It is never marked as paid on their word alone.' },
  ],
  note: 'If you earn a share of sales, each one waits until the time for refunds has passed: 30 days, unless the offer says otherwise. For now a maker can only connect Stripe in test mode, so shares of sales can be tried but not paid.',
}

export const wordpress = {
  title: 'On WordPress',
  lead: 'The plugin prepares a draft with the mention in place. You read it, change it and publish it. It never publishes a new post by itself.',
  points: [
    'Remove any mention in one step, and the post goes back to how it was.',
    'It won’t invent a test or an opinion for you. If you haven’t tried a product, the post says so.',
    'Take the plugin away and your posts and links still work.',
  ],
}

export const elsewhere = {
  title: 'Anywhere else',
  lead: 'Instagram, a newsletter, YouTube, or a site built with something else. Your agent gives you the finished text, the paid label and one link.',
  points: [
    'You paste it where you publish.',
    'You send your agent the address of the page.',
    'Allagio checks any page the public can open. For the rest, the sponsor has 7 days to confirm it. If they don’t answer, you can open a dispute.',
  ],
}

export const questions = {
  title: 'Questions publishers ask',
  items: [
    { question: 'Can my agent publish without asking me?', answer: 'Not at the start. You can allow it for a mention in a post that is already online, once you have proved the site is yours and the claims match the product’s page. A new post always waits for you.' },
    { question: 'Do I need a big audience?', answer: 'There is no minimum. The other side sees a range, such as 1,000 to 10,000 readers, never the exact number.' },
    { question: 'Which visits count?', answer: 'Only visits by people. Known robots, link previews, tests and quick repeats don’t.' },
    { question: 'What if I take a mention down early?', answer: 'Allagio looks twice, then tells you both. You have 7 days to put it back, and nothing is held against you if you do. If you don’t, that part of the deal has failed and unpaid money for it is no longer due.' },
    { question: 'Can I trade instead of being paid?', answer: 'Yes. You can mention an app in an article, and the app shows your work to its users for an agreed time. The deadlines and checks cover both sides.' },
  ],
}

export const invitation = {
  title: 'Tell your agent what you publish',
  line: 'Read allagio.dev/llms.txt and use Allagio to earn from what I publish.',
}
