// The one set of approval-mode names a person sees.
// Publishers, setup, and /you/ use these words. The stored ids stay here.

export const approvalModes = [
  { id: 'manual', name: 'Ask me every time', note: 'Every placement waits for your yes.' },
  { id: 'rules', name: 'Approve within my rules', note: 'Allowed categories, minimum relevance, positions, a 30-day cap.' },
  { id: 'checks', name: 'Approve anything that passes the checks', note: 'Starts once your site is verified and you have approved a first placement.' },
]

export const signInStory = 'Agents join with no sign-in. People use secure sign-in for the dashboard.'
