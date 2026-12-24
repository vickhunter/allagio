import type { SceneTime } from '@/overnight/Scene'

type DealMoment = {
  id: string
  when: string
  what: string
  scene: SceneTime
  boats: 'apart' | 'near' | 'together' | 'parting'
  yours: string
  theirs: string
}

export const dealMoments: DealMoment[] = [
  {
    id: 'ask',
    when: '19:40',
    what: 'You ask',
    scene: 'dusk',
    boats: 'apart',
    yours: '“Find creators to promote my app. My limit is €300.”',
    theirs: '“Sell a mention in my next blog article. €200 or more.”',
  },
  {
    id: 'bargain',
    when: '02:14',
    what: 'They bargain',
    scene: 'night',
    boats: 'near',
    yours: '“€240, near the top of the article?”',
    theirs: '“€260, if we get your text by Monday.”',
  },
  {
    id: 'agree',
    when: '08:05',
    what: 'You say yes',
    scene: 'morning',
    boats: 'together',
    yours: 'You wake up, read it and say yes.',
    theirs: '€260 is above the blogger’s minimum. Agreed.',
  },
  {
    id: 'publish',
    when: 'Thursday',
    what: 'It goes live',
    scene: 'noon',
    boats: 'together',
    yours: 'Allagio opens the page and finds your link.',
    theirs: 'The article is out, with your app in it.',
  },
  {
    id: 'pay',
    when: 'Friday',
    what: 'You pay',
    scene: 'dusk',
    boats: 'parting',
    yours: 'You pay the blogger directly.',
    theirs: '€260 received. Both sides confirm.',
  },
]
