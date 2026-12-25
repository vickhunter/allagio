<?php

require_once __DIR__ . '/studio-harness.php';

$disclosed = '<p>Disclosure: this post has affiliate links.</p>';

$paid = array(
    'https://www.amazon.it/dp/B0?tag=blog-21' => true,
    'https://amzn.to/3abc' => true,
    'https://www.awin1.com/cread.php?awinmid=1' => true,
    'https://tool.example/?ref=ada' => true,
    'https://tool.example/?a=1&amp;via=ada' => true,
    'https://blog.example/go/11111111-1111-4111-8111-111111111111' => true,
    '/recommends/tool' => true,
    'https://api.example/v1/go/11111111-1111-4111-8111-111111111111' => true,
    'https://www.amazon.it/dp/B0' => false,
    'https://notamazon.example/?tag=php' => false,
    'https://tool.example/pricing' => false,
    'https://blog.example/another-post?ref=menu' => false,
    'https://myamzn.to.example/x' => false,
    'https://twitter.com/intent/tweet?url=x&amp;via=me' => false,
    'https://github.com/tool/tool?ref=readme' => false,
    '#top' => false,
    'mailto:ada@blog.example' => false,
);
foreach ($paid as $href => $expected) {
    $links = Affilio_Audit::links('<a href="' . $href . '">x</a>');
    check(Affilio_Audit::is_affiliate_link($links[0], array()) === $expected, 'wrong paid link answer for ' . $href);
}

$post = studio_post($disclosed . '<p><a class=\'x\' title="a > b" href="https://amzn.to/1" rel="noopener">one</a> <a href="https://amzn.to/2" rel="nofollow sponsored">two</a> <a href="https://amzn.to/3">three</a></p>');
$finding = studio_finding($post, 'mark_sponsored');
check(count($finding['edits']) === 2, 'an already marked link was offered again');
check($finding['edits'][0]['new'] === '<a class=\'x\' title="a > b" href="https://amzn.to/1" rel="noopener sponsored nofollow">', 'the first link was rewritten as ' . $finding['edits'][0]['new']);
check($finding['edits'][1]['new'] === '<a href="https://amzn.to/3" rel="sponsored nofollow">', 'the bare link was rewritten as ' . $finding['edits'][1]['new']);
check(studio_types($post) === array('mark_sponsored'), 'the existing disclosure was not recognised');

$commented = studio_post($disclosed . '<!-- <a href="https://amzn.to/1">old</a> --><p>Text</p>');
check(studio_types($commented) === array(), 'a link inside a comment was reported');

$GLOBALS['user_locale'] = 'it_IT';
$post = studio_post("<!-- wp:paragraph -->\n<p><a href=\"https://amzn.to/1\" rel=\"sponsored\">Zaino</a></p>\n<!-- /wp:paragraph -->");
$finding = studio_finding($post, 'add_disclosure');
check(strpos($finding['edits'][0]['new'], 'alcuni link in questa pagina sono affiliati') !== false, 'the disclosure is not in the language of the post');
check(strpos($finding['edits'][0]['new'], '<!-- wp:paragraph {"className":"allagio-disclosure"} -->') === 0, 'the disclosure is not a block');
$GLOBALS['user_locale'] = 'en_US';

foreach (array(
    'Nota: alcuni link sono affiliati.',
    'As an Amazon Associate I earn from qualifying purchases.',
    'Se compri da qui ricevo una piccola commissione.',
    'I may earn a small commission if you buy.',
    'Articolo sponsorizzato',
    'Algunos enlaces son de afiliado.',
) as $sentence) {
    check(Affilio_Audit::discloses_affiliation($sentence), 'not recognised as a disclosure: ' . $sentence);
}
foreach (array('La Commissione europea ha deciso.', 'The best affiliate for shoes.', 'Read this link.') as $sentence) {
    check(!Affilio_Audit::discloses_affiliation($sentence), 'wrongly recognised as a disclosure: ' . $sentence);
}

$mixed = '<p>Questo zaino è comodo per un viaggio di una settimana e non pesa, anche con il computer. <a href="https://amzn.to/1" rel="sponsored">Zaino</a></p>';
$finding = studio_finding(studio_post($mixed), 'add_disclosure');
check(strpos($finding['edits'][0]['new'], 'alcuni link') !== false, 'an Italian post on an English site got another language');
check(Affilio_Text::detect('The backpack is light and it fits the seat of your plane, but this is not for you.') === 'en', 'English was not detected');
check(Affilio_Text::detect('Zaino') === '', 'a language was guessed from one word');

$greek = studio_post('<p><a href="https://amzn.to/1" rel="sponsored">x</a></p>', array('locale' => 'el'));
$finding = studio_finding($greek, 'add_disclosure');
check($finding && $finding['edits'] === array(), 'a disclosure was written in the wrong language');

$GLOBALS['options']['affilio_relationships'] = array(studio_partner(array()));
$post = studio_post('<h2>Semrush</h2><p><code>Semrush</code> [box name="Semrush"] MySemrush semrush.com, and Semrush works. Semrush again.</p>');
$finding = studio_finding($post, 'link_mention');
check($finding !== null, 'the unlinked partner was not found');
check(count($finding['edits']) === 2, 'the link came without a disclosure');
$linked = $finding['edits'][1];
check($linked['new'] === '<a href="https://semrush.sjv.io/abc" rel="sponsored nofollow">Semrush</a>', 'the mention became ' . $linked['new']);
check(substr($post->post_content, $linked['start'] - 5, 5) === ' and ' || substr($post->post_content, $linked['start'] - 4, 4) === 'and ', 'the wrong mention was linked at ' . $linked['start']);
foreach (array('<p>Semrush, <a href="https://semrush.com/x">site</a></p>', '<p>Semrush, <a href="https://semrush.sjv.io/other">site</a></p>', '<p>Semrushing</p>', '<p><a href="/a">Semrush</a></p>') as $content) {
    check(!in_array('link_mention', studio_types(studio_post($content)), true), 'a link was offered in ' . $content);
}

$GLOBALS['options']['affilio_relationships'] = array(studio_partner(array('type' => 'ambassador')));
check(in_array('add_disclosure', studio_types(studio_post('<p>I like <a href="https://www.semrush.com/">Semrush</a>.</p>')), true), 'the ambassador role was not reported');
check(in_array('mark_sponsored', studio_types(studio_post('<p>I like <a href="https://www.semrush.com/">Semrush</a>.</p>')), true), 'the ambassador link was not reported');
check(!in_array('add_disclosure', studio_types(studio_post('<p>I am an ambassador for Semrush.</p>')), true), 'the ambassador disclosure was not recognised');
$GLOBALS['options']['affilio_relationships'] = array(studio_partner(array('type' => 'own', 'url' => 'https://semrush.com/')));
$finding = studio_finding(studio_post('<p>I built Semrush.</p>'), 'link_mention');
check($finding['edits'][0]['new'] === '<a href="https://semrush.com/">Semrush</a>', 'an own product was marked as sponsored');
$GLOBALS['options']['affilio_relationships'] = array();

$old = array('post_modified_gmt' => gmdate('Y-m-d H:i:s', time() - 100 * 86400));
$post = studio_post('<p>It costs 1.299,00 € or $49.</p>', $old);
$finding = studio_finding($post, 'stale_prices');
check(strpos($finding['detail'], '1.299,00 €, $49') !== false, 'the prices were read as ' . $finding['detail']);
update_post_meta($post->ID, '_affilio_prices_checked', gmdate('Y-m-d'));
check(studio_types($post) === array(), 'checked prices were reported again');
check(studio_types(studio_post('<p>In 2023 there were 49 people.</p>', $old)) === array(), 'plain numbers were read as prices');

$saved = Affilio_Relationships::save(array(array('name' => 'Tool', 'type' => 'affiliate', 'url' => 'http://tool.example')));
check(is_wp_error($saved), 'an http partner link was saved');
$saved = Affilio_Relationships::save(array(array('name' => 'Tool', 'type' => 'own', 'url' => 'https://www.tool.example/x')));
check($saved[0]['domain'] === 'tool.example' && $saved[0]['id'] !== '', 'the partner was saved without a domain or id');

require_once __DIR__ . '/fixtures/sponsored.php';
$placement = affilio_sponsored_fixture();
$href = home_url('/go/' . $placement['id']);
$card = Affilio_A2UI::render($placement, $placement['id'], $href);
$name = strtok($placement['copy'], ' ');
check($card !== '' && strpos($card, $name) !== false, 'the sponsored card fixture did not render');
$GLOBALS['options']['affilio_relationships'] = array(studio_partner(array('name' => $name)));
$carded = "<!-- wp:html -->\n" . $card . "\n<!-- /wp:html -->\n<p class=\"affilio-disclosure-" . $placement['id'] . '">' . $placement['disclosure'] . '</p>';
check(studio_types(studio_post($carded)) === array(), 'a change was offered inside a sponsored card');
$finding = studio_finding(studio_post($carded . '<p>I like ' . $name . '.</p>'), 'link_mention');
check($finding['edits'][0]['start'] > strlen($carded), 'the mention outside the card was not used');
list($released, $links) = Affilio_Portability::release($card, 'https://api.example/v1');
check(strpos($released, $href) === false && Affilio_Portability::restore($released, $links) === $card, 'the card link does not survive deactivation');

echo "ok\n";
