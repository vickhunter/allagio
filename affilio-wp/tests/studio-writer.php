<?php

require_once __DIR__ . '/studio-harness.php';

class Studio_Prompt {
    public function __construct($text) { $GLOBALS['prompt'] = array('text' => $text); }
    public function using_system_instruction($text) { $GLOBALS['prompt']['system'] = $text; return $this; }
    public function using_max_tokens($count) { return $this; }
    public function as_json_response($schema) { return $this; }
    public function is_supported_for_text_generation() { return true; }
    public function generate_text() { return $GLOBALS['answer']; }
}
function wp_ai_client_prompt($text = null) { return new Studio_Prompt($text); }
function wp_supports_ai() { return $GLOBALS['ai']; }
function remove_filter($name, $callback, $priority = 10) { unset($GLOBALS['filters'][$name]); return true; }
function wp_safe_remote_get($url, $args = array()) {
    return array('headers' => array('content-type' => $GLOBALS['source_type']), 'response' => array('code' => $GLOBALS['source_code']), 'body' => $GLOBALS['source_body']);
}
function wp_insert_post($values, $error = false) {
    $GLOBALS['inserted'] = $values;
    $post = studio_post(stripslashes($values['post_content']), array('post_status' => $values['post_status']));
    foreach ($values['meta_input'] as $key => $value) { update_post_meta($post->ID, $key, $value); }
    return $post->ID;
}

$GLOBALS['ai'] = true;
$GLOBALS['source_code'] = 200;
$GLOBALS['source_type'] = 'text/html; charset=UTF-8';
$GLOBALS['source_body'] = '<html><head><title>Tool pricing</title></head><body><nav>Menu $999</nav><p>The Pro plan costs $49 a month.</p><p>' . str_repeat('It exports reports. ', 20) . '</p></body></html>';
$writer = new Affilio_Writer();
$brief = array('topic' => 'Tool review', 'kind' => 'review', 'language' => 'en', 'notes' => '', 'sources' => array('https://tool.example/pricing'));

function run_step($step, $values) {
    global $writer;
    return $writer->$step(new Affilio_Test_Request(array(), $values));
}

$GLOBALS['answer'] = '{"questions":["How long did you use it?","What failed?"]}';
$questions = run_step('questions', $brief);
check($questions['questions'][1] === 'What failed?', 'the questions were lost');
check(strpos($GLOBALS['prompt']['text'], 'The Pro plan costs $49') !== false, 'the source text did not reach the prompt');
check(strpos($GLOBALS['prompt']['text'], '$999') === false, 'the site menu reached the prompt');

$GLOBALS['answer'] = '{"title":"Tool","sections":[{"heading":"Price","point":"What it costs"}]}';
check(is_wp_error(run_step('outline', $brief)), 'a review without any experience was accepted');
check(is_wp_error(run_step('outline', array_merge($brief, array('untested' => true, 'sources' => array())))), 'an untested review without sources was accepted');
$unhelpful = array(array('question' => 'How long have you used the product, and what did you measure?', 'answer' => 'no'));
check(is_wp_error(run_step('outline', array_merge($brief, array('answers' => $unhelpful)))), 'the text of a question counted as experience');
$answered = array_merge($brief, array('answers' => array(array('question' => 'How long?', 'answer' => 'I ran it on three sites for two months.'))));
check(run_step('outline', $answered)['title'] === 'Tool', 'answers did not count as experience');
check(!is_wp_error(run_step('outline', array_merge($brief, array('kind' => 'tutorial')))), 'a tutorial was refused');

$outline = array('title' => 'Tool', 'sections' => array(array('heading' => 'Price', 'point' => 'What it costs')));
$GLOBALS['answer'] = "```json\n" . json_encode(array(
    'title' => 'Tool: cos’è "davvero" \\ <b>x</b>',
    'sections' => array(array(
        'heading' => 'Price',
        'paragraphs' => array('The Pro plan costs $49 a month. I tested it for a week. It has a 14% discount.', 'Teams pay $80.'),
        'list' => array('Exports <script>alert(1)</script> reports'),
    )),
    'claims' => array(
        array('text' => 'The Pro plan costs $49 a month.', 'source' => 1, 'quote' => 'The Pro plan costs $49'),
        array('text' => 'It has a 14% discount.', 'source' => 1, 'quote' => 'a 14% discount for all'),
    ),
)) . "\n```";
$result = run_step('draft', array_merge($brief, array('untested' => true, 'outline' => $outline)));
check(!is_wp_error($result), 'the draft failed');
check($GLOBALS['inserted']['post_status'] === 'draft', 'the post was not saved as a draft');
$content = get_post($result['id'])->post_content;
check($result['removed'] === 1 && strpos($content, 'I tested it') === false, 'an invented test stayed in the draft');
check(strpos($content, 'I have not tested the products in this article.') !== false, 'the draft does not say it was not tested');
check(strpos($content, '<a href="https://tool.example/pricing">Tool pricing</a>, checked on ' . gmdate('Y-m-d')) !== false, 'the source and its date are missing');
check(strpos($content, '<script') === false, 'markup from the model reached the post');
check(array_column($result['claims'], 'status') === array('found', 'missing'), 'the claims were not checked against the source');
check($result['check'] === array(array('text' => 'Teams pay $80.', 'why' => 'figure')), 'the unknown figure was not flagged once');
check(get_post_meta($result['id'], '_affilio_claims', true)['claims'][0]['url'] === 'https://tool.example/pricing', 'the claim lost its source');

$result = run_step('draft', array_merge($answered, array('outline' => $outline)));
check($result['removed'] === 0 && in_array('experience', array_column($result['check'], 'why'), true), 'a sentence about experience was not shown to the author');

$GLOBALS['answer'] = json_encode(array(
    'title' => 'I tested Tool for 30 days',
    'sections' => array(array('heading' => 'My experience', 'paragraphs' => array('It costs $9 a month.', 'Consigliamo Tool a tutti. It exports reports.'), 'list' => array())),
    'claims' => array(),
));
$GLOBALS['source_body'] = str_replace('$49', '$49.99 or $19.9', $GLOBALS['source_body']);
$GLOBALS['transients'] = array();
$result = run_step('draft', array_merge($brief, array('untested' => true, 'outline' => $outline)));
check($result['title'] === 'Tool review' && $result['removed'] === 3, 'a title or heading still claims a test: ' . json_encode($result));
check(array_column($result['check'], 'text') === array('It costs $9 a month.'), 'part of a longer price confirmed a wrong one');
$GLOBALS['source_type'] = 'application/pdf';
$GLOBALS['transients'] = array();
check(is_wp_error(run_step('questions', $brief)), 'a PDF was read as text');
$GLOBALS['source_type'] = 'text/html';

$draft = get_post($result['id']);
$GLOBALS['app_password'] = 'agent-password';
$data = Affilio_Writer::keep_agent_drafts_unpublished(array('post_status' => 'publish'), array('ID' => $draft->ID));
check($data['post_status'] === 'draft', 'an agent published a drafted post');
$draft->post_status = 'trash';
$data = Affilio_Writer::keep_agent_drafts_unpublished(array('post_status' => 'publish'), array('ID' => $draft->ID));
check($data['post_status'] === 'trash', 'an agent published a drafted post from the trash');
$draft->post_status = 'draft';
$GLOBALS['app_password'] = null;
$data = Affilio_Writer::keep_agent_drafts_unpublished(array('post_status' => 'publish'), array('ID' => $draft->ID));
check($data['post_status'] === 'publish', 'a person could not publish the draft');

$GLOBALS['posts'] = array_slice($GLOBALS['posts'], 0, 0);
for ($count = 0; $count < 5; $count++) { studio_post('<p>x</p>', array('post_status' => 'draft')); }
$blocked = run_step('draft', array_merge($answered, array('outline' => $outline)));
check(is_wp_error($blocked) && $blocked->get_error_data()['status'] === 409, 'a sixth waiting draft was written');

$GLOBALS['source_code'] = 404;
check(is_wp_error(run_step('questions', array_merge($brief, array('sources' => array('https://gone.example/'))))), 'an unreadable source was ignored');
check(is_wp_error(run_step('questions', array_merge($brief, array('sources' => array('http://plain.example/'))))), 'an http source was read');
$GLOBALS['ai'] = false;
$offline = run_step('questions', array_merge($brief, array('sources' => array())));
check(is_wp_error($offline) && $offline->get_error_data()['status'] === 503, 'writing without a provider did not explain itself');

foreach (array('I have used it for years.', 'L\'ho provato ieri.', 'J\'ai testé ce produit.', 'Ich habe das Gerät getestet.', 'Lo he probado.', 'Consigliamo Semrush a tutti.', 'It works really well for me.') as $text) {
    check(Affilio_Writer::claims_experience($text), 'missed: ' . $text);
}
foreach (array('Users can export reports.', 'Il consiglio è confrontare i piani.', 'You can use it offline.', 'Automatizza i test A/B.') as $text) {
    check(!Affilio_Writer::claims_experience($text), 'wrongly flagged: ' . $text);
}

echo "ok\n";
