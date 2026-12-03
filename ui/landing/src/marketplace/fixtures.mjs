// TEST catalog for local dev (?catalogFixtures=1) and the marketplace tests.
// The production bundle does not import this module. The verified tier is
// empty on purpose. Commission lines quote no number: the live text has to
// come from the program page, not from here.

export function catalogFixtureRows() {
  return [
    {
      offer_id: 'fix_joined_lantern',
      product_name: 'Lantern Desk',
      product_tagline: 'A desk tool on a listed program.',
      listing_trust: 'joined',
      last_checked: '2026-11-02',
    },
    {
      offer_id: 'fix_joined_harbor',
      product_name: 'Harbor Notes',
      product_tagline: 'Notes for a listed program.',
      listing_trust: 'joined',
      last_checked: '2026-11-20',
    },
    {
      offer_id: 'fix_unverified_cedar',
      product_name: 'Cedar Mail',
      product_tagline: 'Mail for a listed program.',
      listing_trust: 'unverified',
      last_checked: '2026-11-18',
      source_url: 'https://programs.test/cedar',
      commission_text: 'Publishers earn a share of each referred sale.',
      commission_source: 'https://programs.test/cedar/rates',
      apply_url: 'https://programs.test/cedar/apply',
    },
    {
      offer_id: 'fix_unverified_pebble',
      product_name: 'Pebble Forms',
      product_tagline: 'Forms for a listed program.',
      listing_trust: 'unverified',
      last_checked: '2026-11-25',
      source_url: 'https://programs.test/pebble',
      commission_text: 'A thank-you for each referred signup.',
      commission_source: 'https://programs.test/pebble/rates',
      apply_url: 'https://programs.test/pebble/apply',
    },
    {
      offer_id: 'fix_unverified_kiln',
      product_name: 'Kiln Docs',
      product_tagline: 'Docs for a listed program.',
      listing_trust: 'unverified',
      last_checked: '2026-10-30',
      source_url: 'https://programs.test/kiln',
      commission_text: 'A share of the first paid month.',
      commission_source: 'https://programs.test/kiln/rates',
      apply_url: 'https://programs.test/kiln/apply',
    },
  ]
}
