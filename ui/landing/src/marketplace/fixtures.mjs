// TEST catalog for local dev (?catalogFixtures=1) and the marketplace tests.
// The production bundle does not import this module. Names are example.com
// programs. The verified tier is empty on purpose. Commission lines quote no
// number: the live text has to come from the program page, not from here.

export function catalogFixtureRows() {
  return [
    {
      offer_id: 'fix_joined_lantern',
      product_name: 'Example Lantern Desk',
      product_tagline: 'A desk tool on an example program.',
      listing_trust: 'joined',
      last_checked: '2026-11-02',
    },
    {
      offer_id: 'fix_joined_harbor',
      product_name: 'Example Harbor Notes',
      product_tagline: 'Notes for an example program.',
      listing_trust: 'joined',
      last_checked: '2026-11-20',
    },
    {
      offer_id: 'fix_unverified_cedar',
      product_name: 'Example Cedar Mail',
      product_tagline: 'Mail for an example program.',
      listing_trust: 'unverified',
      last_checked: '2026-11-18',
      source_url: 'https://programs.example.com/cedar',
      commission_text: 'Publishers earn a share of each referred sale.',
      commission_source: 'https://programs.example.com/cedar/rates',
      apply_url: 'https://programs.example.com/cedar/apply',
    },
    {
      offer_id: 'fix_unverified_pebble',
      product_name: 'Example Pebble Forms',
      product_tagline: 'Forms for an example program.',
      listing_trust: 'unverified',
      last_checked: '2026-11-25',
      source_url: 'https://programs.example.com/pebble',
      commission_text: 'A thank-you for each referred signup.',
      commission_source: 'https://programs.example.com/pebble/rates',
      apply_url: 'https://programs.example.com/pebble/apply',
    },
    {
      offer_id: 'fix_unverified_kiln',
      product_name: 'Example Kiln Docs',
      product_tagline: 'Docs for an example program.',
      listing_trust: 'unverified',
      last_checked: '2026-10-30',
      source_url: 'https://programs.example.com/kiln',
      commission_text: 'A share of the first paid month.',
      commission_source: 'https://programs.example.com/kiln/rates',
      apply_url: 'https://programs.example.com/kiln/apply',
    },
  ]
}
