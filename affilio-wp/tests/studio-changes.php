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
check(strpos($view['findings'][0]['preview'][0]['after'], 'rel="sponsored"') !== false, 'the preview does not show the new mark');
check(strpos($view['findings'][1]['preview'][0]['after'], '<') === false, 'the preview of a sentence shows markup');
$marks = $view['findings'][0]['key'];
$notice = $view['findings'][1]['key'];

$stale = act('apply', $post, array('key' => $marks, 'hash' => 'old'));
check(is_wp_error($stale) && $stale->get_error_data()['status'] === 409 && $post->post_content === $original, 'a change was applied to a post that had changed');

$view = act('apply', $post, array('key' => $marks));
check(substr_count($post->post_content, 'rel="sponsored"') === 2, 'the links were not marked');
check(count($view['changes']) === 1 && $view['changes'][0]['via'] === 'person', 'the change was not recorded');
act('undo', $post, array('change' => $view['changes'][0]['id']));
check($post->post_content === $original, 'undo did not return the exact earlier text');
check(is_wp_error(act('undo', $post, array('change' => $view['changes'][0]['id']))), 'the same change was undone twice');

$first = act('apply', $post, array('key' => $marks))['changes'][0]['id'];
$second = act('apply', $post, array('key' => $notice))['changes'][0]['id'];
$post->post_content .= "\n<p>Added later.</p>";
act('undo', $post, array('change' => $first));
check(strpos($post->post_content, 'rel="sponsored"') === false, 'the older change was not undone after later edits');
act('undo', $post, array('change' => $second));
check($post->post_content === $original . "\n<p>Added later.</p>", 'undo touched text that was added later');

$third = act('apply', $post, array('key' => $marks))['changes'][0]['id'];
$post->post_content = str_replace('rel="sponsored"', 'rel="sponsored nofollow"', $post->post_content);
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

$id = '11111111-1111-4111-8111-111111111111';
$local = '<a href="https://blog.example/go/' . $id . '" rel="sponsored">x</a> <a href="/go/' . $id . '">y</a> <a href="https://other.example/go/' . $id . '">z</a>';
$released = Affilio_Portability::to_service($local, 'https://api.example/v1');
check(substr_count($released, 'https://api.example/v1/go/' . $id) === 2 && strpos($released, 'https://other.example/go/') !== false, 'links were released as ' . $released);
check(substr_count(Affilio_Portability::to_site($released, 'https://api.example/v1'), 'https://blog.example/go/' . $id) === 2, 'links were not restored');

foreach (Affilio_Patterns::patterns() as $name => $pattern) {
    check($pattern[0] !== '' && substr_count(implode('', $pattern[1]), '<!-- wp:') === substr_count(implode('', $pattern[1]), '<!-- /wp:'), 'pattern ' . $name . ' is not balanced');
}

echo "ok\n";
