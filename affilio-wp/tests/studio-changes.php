<?php

require_once __DIR__ . '/studio-harness.php';

$original = "<!-- wp:paragraph -->\n<p>Perché l’ho scelto: <a href=\"https://amzn.to/1\">uno \\ due</a> <a href=\"https://amzn.to/1\">uno</a></p>\n<!-- /wp:paragraph -->";
$improve = new Affilio_Improve();

function act($action, $post, $values) {
    global $improve;
    return $improve->$action(new Affilio_Test_Request(array_merge(array('id' => $post->ID, 'hash' => md5($post->post_content)), $values)));
}

$post = studio_post($original);
$view = act('show', $post, array());
check(count($view['findings']) === 2, 'expected unmarked links and a missing disclosure');
check(strpos($view['findings'][0]['preview'][0]['after'], 'rel="sponsored nofollow"') !== false, 'the preview does not show the new mark');
check(strpos($view['findings'][1]['preview'][0]['after'], '<') === false, 'the preview of a sentence shows markup');
$marks = $view['findings'][0]['key'];
$notice = $view['findings'][1]['key'];

$stale = act('apply', $post, array('key' => $marks, 'hash' => 'old'));
check(is_wp_error($stale) && $stale->get_error_data()['status'] === 409 && $post->post_content === $original, 'a change was applied to a post that had changed');

$view = act('apply', $post, array('key' => $marks));
check(substr_count($post->post_content, 'rel="sponsored nofollow"') === 2, 'the links were not marked');
check(count($view['changes']) === 1 && $view['changes'][0]['via'] === 'person', 'the change was not recorded');
act('undo', $post, array('change' => $view['changes'][0]['id']));
check($post->post_content === $original, 'undo did not return the exact earlier text');
check(is_wp_error(act('undo', $post, array('change' => $view['changes'][0]['id']))), 'the same change was undone twice');

$first = act('apply', $post, array('key' => $marks))['changes'][0]['id'];
$second = act('apply', $post, array('key' => $notice))['changes'][0]['id'];
$post->post_content .= "\n<p>Added later.</p>";
act('undo', $post, array('change' => $first));
check(strpos($post->post_content, 'rel="sponsored nofollow"') === false, 'the older change was not undone after later edits');
act('undo', $post, array('change' => $second));
check($post->post_content === $original . "\n<p>Added later.</p>", 'undo touched text that was added later');

$third = act('apply', $post, array('key' => $marks))['changes'][0]['id'];
$post->post_content = str_replace('rel="sponsored nofollow"', 'rel="sponsored nofollow ugc"', $post->post_content);
$edited = $post->post_content;
$conflict = act('undo', $post, array('change' => $third));
check(is_wp_error($conflict) && $conflict->get_error_data()['status'] === 409 && $post->post_content === $edited, 'undo guessed where an edited change was');

$post = studio_post($original);
act('dismiss', $post, array('key' => $marks));
check(studio_types($post) === array('add_disclosure'), 'an ignored finding came back');
$post->post_content = str_replace('amzn.to/1', 'amzn.to/2', $post->post_content);
check(in_array('mark_sponsored', studio_types($post), true), 'ignoring old links also hid new ones');

$abilities = new Affilio_Abilities();
$post = studio_post($original);
$input = array('post_id' => $post->ID, 'key' => $marks, 'reason' => 'Search engines ask for it.');
$answer = $abilities->propose_change($input);
check($answer['status'] === 'waiting' && $post->post_content === $original, 'an agent changed a post that was on ask');
$view = act('show', $post, array());
check($view['findings'][0]['proposed']['reason'] === 'Search engines ask for it.', 'the proposal does not reach the person');
act('apply', $post, array('key' => $marks));
check(Affilio_Changes::proposals($post->ID) === array(), 'an approved proposal is still waiting');

$post = studio_post($original);
$input['post_id'] = $post->ID;
Affilio_Changes::save_permissions(array('mark_sponsored' => 'never'));
check($abilities->propose_change($input)['status'] === 'refused' && $post->post_content === $original, 'never did not refuse');
Affilio_Changes::save_permissions(array('mark_sponsored' => 'alone'));
check($abilities->propose_change($input)['status'] === 'applied' && $post->post_content !== $original, 'alone did not apply');
check(Affilio_Changes::active($post->ID)[0]['via'] === 'agent', 'the change does not say an agent made it');

$GLOBALS['options']['affilio_relationships'] = array(studio_partner(array()));
$post = studio_post('<p>Semrush works.</p>');
$input = array('post_id' => $post->ID, 'key' => studio_finding($post, 'link_mention')['key']);
Affilio_Changes::save_permissions(array('link_mention' => 'alone', 'add_disclosure' => 'never'));
check($abilities->propose_change($input)['status'] === 'refused', 'a link brought in a disclosure the owner had forbidden');
Affilio_Changes::save_permissions(array('add_disclosure' => 'ask'));
check($abilities->propose_change($input)['status'] === 'waiting', 'a disclosure on ask did not wait');
$post->post_content = '<p>Something else.</p>';
$listed = $improve->index(new Affilio_Test_Request(array('waiting' => 1)));
check(!in_array($post->ID, array_column($listed['posts'], 'id'), true) && Affilio_Changes::proposals($post->ID) === array(), 'a proposal that no longer applies is still waiting');

$spanish = studio_post('<p>Aviso: algunos enlaces de esta página son de afiliado.</p>');
(new Affilio_Inserter(null))->insert_inline_mention($spanish->ID, '<p>Tool</p>');
check(strpos($spanish->post_content, 'Disclosure:') === false, 'a Spanish disclosure was repeated in English');

check(is_wp_error(Affilio_Changes::save_permissions(array('publish' => 'alone'))), 'an unknown permission was stored');

$request = new Affilio_Test_Request(array('id' => $post->ID));
check($improve->can_change_post($request) === true, 'a person was refused');
$GLOBALS['app_password'] = 'agent-password';
check(is_wp_error($improve->can_change_post($request)) && is_wp_error($improve->can_change_settings()), 'an agent answered its own question');
$GLOBALS['app_password'] = null;
$GLOBALS['session_token'] = '';
check(is_wp_error($improve->can_change_post($request)), 'a request without a browser session was accepted');

$GLOBALS['session_token'] = 'browser-session';
$GLOBALS['app_users'] = array(
    1 => (object) array('ID' => 1, 'display_name' => 'Editor', 'can_edit' => true, 'passwords' => array(
        array('uuid' => 'agent-one', 'name' => 'Claude'),
        array('uuid' => 'agent-two', 'name' => 'Codex'),
    )),
    2 => (object) array('ID' => 2, 'display_name' => 'Reader', 'can_edit' => false, 'passwords' => array(array('uuid' => 'reader-app', 'name' => 'Phone'))),
);
function propose_as($agent, $original, $key) {
    $GLOBALS['app_password'] = $agent;
    $post = studio_post($original);
    $answer = (new Affilio_Abilities())->propose_change(array('post_id' => $post->ID, 'key' => $key));
    $GLOBALS['app_password'] = null;
    return array($answer['status'], $post);
}
function save_choices($site, $agents) {
    global $improve;
    return $improve->save_settings(new Affilio_Test_Request(array('permissions' => $site, 'agents' => $agents)));
}
$settings = save_choices(array('mark_sponsored' => 'ask'), array('agent-one' => array('mark_sponsored' => 'alone'), 'agent-two' => array()));
check(array_column($settings['agents'], 'name') === array('Claude', 'Codex'), 'the settings do not list the connected agents');
list($status, $post) = propose_as('agent-one', $original, $marks);
check($status === 'applied' && Affilio_Changes::active($post->ID)[0]['agent'] === 'Claude', 'the choice for one agent was not used, or its name is missing');
list($status, $post) = propose_as('agent-two', $original, $marks);
check($status === 'waiting' && Affilio_Changes::proposals($post->ID)[$marks]['agent'] === 'Codex', 'the choice for one agent reached another');
check(propose_as('new-agent', $original, $marks)[0] === 'waiting', 'an agent without choices did not follow the site');
save_choices(array('mark_sponsored' => 'never'), array());
check(propose_as('agent-one', $original, $marks)[0] === 'refused', 'never for the site did not win');
save_choices(array('mark_sponsored' => 'alone'), array('agent-one' => array('mark_sponsored' => 'never')));
check(propose_as('agent-one', $original, $marks)[0] === 'refused' && propose_as('agent-two', $original, $marks)[0] === 'applied', 'never for one agent did not refuse only that agent');
check(is_wp_error(save_choices(array(), array('reader-app' => array('mark_sponsored' => 'alone')))), 'a choice was stored for an application that cannot edit posts');
check(is_wp_error(save_choices(array(), array('agent-one' => array('publish' => 'alone')))), 'an unknown permission was stored for an agent');
array_shift($GLOBALS['app_users'][1]->passwords);
save_choices(array('mark_sponsored' => 'ask'), array());
check(is_wp_error(save_choices(array('mark_sponsored' => 'alone'), array('agent-one' => array('mark_sponsored' => 'never')))) && Affilio_Changes::permissions()['mark_sponsored'] === 'ask', 'a refused save loosened the permissions');
save_choices(array(), array('agent-two' => array('mark_sponsored' => 'ask')));
check(array_keys($GLOBALS['options']['affilio_agent_choices']) === array('agent-two'), 'the choices of a removed agent were kept');

$sold = '11111111-1111-4111-8111-111111111111';
$other = '22222222-2222-4222-8222-222222222222';
$unknown = '33333333-3333-4333-8333-333333333333';
$service = 'https://api.example/v1';
$seller = 'https://shop.example/bag?color=red&size=1';
Affilio_Go::remember_fallback($sold, $seller);
Affilio_Go::remember_fallback($other, $seller);
$local = '<a href="https://blog.example/go/' . $sold . '" rel="sponsored">x</a> <a href="https://shop.example/bag?color=red&amp;size=1">mine</a> <a href="/go/' . $other . '">y</a> <a href="https://blog.example/go/' . $unknown . '">z</a> <a href="https://other.example/go/' . $sold . '">w</a>';
list($released, $links) = Affilio_Portability::release($local, $service);
check(preg_match_all('/shop\.example/', $released) === 3 && strpos($released, 'blog.example') === false && strpos($released, 'rel="sponsored"') !== false, 'links do not go to the seller: ' . $released);
check(strpos($released, $service . '/go/' . $unknown) !== false && strpos($released, 'https://other.example/go/' . $sold) !== false, 'a link without a known seller, or of another site, went wrong: ' . $released);
$home = str_replace('"/go/', '"https://blog.example/go/', $local);
check(Affilio_Portability::restore($released, $links) === $home, 'links were not restored: ' . Affilio_Portability::restore($released, $links));
check(Affilio_Portability::restore(str_replace('&#038;', '&amp;', $released), $links) === $home, 'links were not restored after the editor saved the post');
list($single, $one) = Affilio_Portability::release('<a href="/go/' . $sold . '">x</a>', $service);
check(substr_count(Affilio_Portability::restore($single . ' <a href="' . $seller . '">new</a>', $one), '/go/' . $sold) === 0, 'a link the author added became sponsored');
$edited = str_replace('mine</a>', 'mine</a> <a href="https://shop.example/bag?color=red&amp;size=1">new</a>', $released);
check(strpos(Affilio_Portability::restore($edited, $links), 'https://blog.example/go/' . $sold) === false, 'restoring guessed which link was sponsored');
list($released, $links) = Affilio_Portability::release('<a href="/go/' . $sold . '">x</a> <a href="/go/' . $sold . '">y</a>', '');
check(substr_count(Affilio_Portability::restore(substr($released, 0, strpos($released, '</a>') + 4), $links), '/go/' . $sold) === 1, 'the link that was left was not restored');
check(Affilio_Portability::release('<a href="https://blog.example/go/' . $unknown . '">z</a>', '')[1] === array(), 'a link with nowhere to go was changed');

foreach (Affilio_Patterns::patterns() as $name => $pattern) {
    check($pattern[0] !== '' && substr_count(implode('', $pattern[1]), '<!-- wp:') === substr_count(implode('', $pattern[1]), '<!-- /wp:'), 'pattern ' . $name . ' is not balanced');
}

echo "ok\n";
