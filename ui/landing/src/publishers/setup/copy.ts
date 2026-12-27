export const hero = {
  title: 'Set up WordPress.',
  lead: 'Install the plugin, tidy your old posts, and connect your agent when you are ready. It never publishes a new post by itself.',
  needs: 'Needs WordPress 6.2 and PHP 7.4, or newer. It is not in the WordPress.org store yet.',
}

export const improve = {
  title: 'Useful before you have an account',
  lead: 'Open Allagio, then Improve posts. It reads your posts on your own site and sends nothing out.',
  finds: [
    'Paid links that are not marked as paid',
    'Posts that earn money but don’t tell the reader',
    'Prices nobody has checked for 90 days',
    'Partners you mention without your link',
  ],
  undo: 'You see each change before and after, and you can undo it.',
}

export const install = {
  title: 'Four steps to your first offer',
  steps: [
    { name: 'Install it', detail: 'In WordPress, open Plugins, then Add Plugin, then Upload Plugin. Choose the file you downloaded, install it and activate it.' },
    { name: 'Connect the site', detail: 'Open Allagio, then Settings. It tells you how many posts it will send before you press the button. There is no key to copy.' },
    { name: 'Make it yours', detail: 'Open Allagio, then Distribution. You get a link to sign in on allagio.dev and confirm that this is your site. The link works once, for 10 minutes.' },
    { name: 'Choose what your agent may do', detail: 'For each step you pick: your agent decides, it asks you, or it is off. Agreeing to a deal waits for you until you change it. A new post always does.' },
  ],
}

export const privacy = [
  {
    title: 'What leaves your site',
    when: 'Only after you connect.',
    items: ['Your site’s address and name', 'The posts you have already published', 'A draft, if you ask Allagio to look at it', 'A count of the clicks on links from Allagio'],
  },
  {
    title: 'What stays',
    when: 'Connected or not.',
    items: ['Your other drafts and private posts', 'Your WordPress password'],
  },
]

export const questions = {
  title: 'Good to know',
  items: [
    { question: 'What happens when an offer fits?', answer: 'The plugin prepares a draft with the mention in place. At most five wait at a time. You read it, change it and publish it.' },
    { question: 'Can a mention go live without me?', answer: 'A new site waits for a person to approve each placement before it is published. That starting choice stays when automatic checks are available.' },
    { question: 'Can I try it on a site on my computer?', answer: 'Improve posts works there. Connecting doesn’t, because Allagio has to be able to open your pages.' },
    { question: 'Can it write for me?', answer: 'Yes, with WordPress 7.0 and an AI service you add in WordPress. It won’t invent a test or an opinion for you.' },
    { question: 'What if I switch it off?', answer: 'Your posts stay. Links from Allagio open the seller’s page directly, and their clicks aren’t counted until you switch it on again.' },
    { question: 'What if I delete it?', answer: 'Your posts stay. The connection is kept in case you come back, unless you tick “Also remove the connection to Allagio” first.' },
  ],
}

export const elsewhere = {
  title: 'Not on WordPress?',
  line: 'Read allagio.dev/llms.txt and use Allagio to earn from what I publish.',
  note: 'It works for Instagram, a newsletter or any other site. You paste the finished text where you publish.',
}
