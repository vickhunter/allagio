<?php

require __DIR__ . '/bootstrap.php';
require dirname(__DIR__) . '/affilio.php';

$GLOBALS['options']['affilio_api_url_override'] = 'https://api.example.test/v1';
$GLOBALS['options']['affilio_api_key'] = 'site-key';

$service = array('spaces' => array(), 'linked' => true, 'known' => true, 'refuse' => null, 'proved' => false, 'provable' => false, 'waiting_url' => 'https://api.example.test/owner/deals?ask=sp_1');
add_filter('pre_http_request', function ($pre, $args, $url) use (&$service) {
    $path = substr($url, strlen('https://api.example.test/v1'));
    $reply = function ($code, $data) { return array('response' => array('code' => $code), 'body' => json_encode($data)); };
    if ($path === '/sites/current') {
        return $reply(200, array('site_id' => 'site-1', 'verified' => $service['proved'], 'verification_token' => 'orv_token'));
    }
    if ($path === '/sites/site-1/verify') {
        $service['proved'] = $service['provable'];
        return $reply($service['proved'] ? 200 : 422, array());
    }
    if (strpos($path, '/spaces') !== 0) {
        return $reply(200, array());
    }
    if (!$service['known']) {
        return $reply(404, array());
    }
    if (!$service['linked']) {
        return $reply(409, array('body' => array('message' => 'Connect the site first.')));
    }
    if ($args['method'] === 'GET') {
        return $reply(200, array('spaces' => $service['spaces']));
    }
    if ($service['refuse']) {
        return $reply(400, array('body' => $service['refuse']));
    }
    if (substr($path, -7) === '/verify') {
        $service['spaces'][0]['verified'] = $service['proved'] ? array('domain') : array();
        return $reply(200, array('space' => $service['spaces'][0]));
    }
    if (substr($path, -9) === '/withdraw') {
        $service['spaces'][0]['status'] = 'withdrawn';
        return $reply(200, array('id' => 'sp_1', 'status' => 'withdrawn'));
    }
    $service['spaces'] = array(array_merge(array('id' => 'sp_1'), $service['spaces'][0] ?? array(), json_decode($args['body'], true), array('status' => 'waiting')));
    return $reply(200, array('space' => $service['spaces'][0], 'waiting' => array('url' => $service['waiting_url'])));
}, 10, 3);

$listing = new Affilio_Listing(new Affilio_API());
$page = function () use ($listing) {
    ob_start();
    $listing->render();
    return ob_get_clean();
};
$writes = function () {
    return array_values(array_filter($GLOBALS['http'], function ($call) { return $call['args']['method'] !== 'GET' && strpos($call['url'], '/v1/spaces') !== false; }));
};

$html = $page();
check(strpos($html, 'This blog is not listed') !== false, 'the offer is missing');
check(strpos($html, 'value="Ada Admin Blog"') !== false && strpos($html, 'https://blog.example/') !== false, 'the owner does not see what is shown');
check(strpos($html, 'value="en"') !== false, 'the language of the site is not suggested');
check($writes() === array(), 'opening the page listed the blog');

$service['refuse'] = array('message' => 'topics takes up to 5 lowercase subjects.', 'field' => '/topics');
$listing->apply(array('step' => 'save', 'space' => '', 'title' => 'My "own" name', 'topics' => 'a', 'languages' => 'en', 'audience' => '1k-10k'));
$html = $page();
check(strpos($html, 'Write up to 5 short subjects') !== false && strpos($html, 'My &quot;own&quot; name') !== false, 'a refusal lost the reason or what was typed');
check(strpos($page(), 'Write up to 5 short subjects') === false, 'the reason is shown twice');
$service['refuse'] = null;

$GLOBALS['http'] = array();
$listing->apply(array('step' => 'save', 'space' => '', 'title' => 'Ada writes', 'topics' => 'Slow Travel, photography,', 'languages' => 'en, it', 'audience' => '<1k'));
$sent = $writes();
check(count($sent) === 1 && $sent[0]['args']['method'] === 'POST' && $sent[0]['args']['headers']['X-API-Key'] === 'site-key', 'the listing was not sent once with the site key');
check(json_decode($sent[0]['args']['body'], true) == array('title' => 'Ada writes', 'topics' => array('slow-travel', 'photography'), 'languages' => array('en', 'it'), 'audience' => '<1k', 'kind' => 'web.article', 'url' => 'https://blog.example/'), 'sent ' . $sent[0]['args']['body']);
$html = $page();
check(strpos($html, 'waits for your yes in Allagio') !== false && strpos($html, 'https://api.example.test/owner/deals?ask=sp_1') !== false, 'the owner is not sent to Allagio');
check(strpos($html, 'does not take your blog off the list') !== false, 'the page does not say what deleting the plugin does');

$service['waiting_url'] = 'https://elsewhere.example/owner';
delete_option(Affilio_Listing::APPROVAL_OPTION);
$GLOBALS['http'] = array();
$listing->apply(array('step' => 'save', 'space' => 'sp_1', 'title' => 'Ada travels', 'topics' => '', 'languages' => 'en', 'audience' => '9 million'));
$sent = $writes();
check($sent[0]['args']['method'] === 'PATCH' && substr($sent[0]['url'], -12) === '/spaces/sp_1', 'a change did not reach the same listing');
check(json_decode($sent[0]['args']['body'], true) == array('title' => 'Ada travels', 'topics' => array(), 'languages' => array('en'), 'audience' => ''), 'changed ' . $sent[0]['args']['body']);
check(strpos($page(), 'elsewhere.example') === false, 'a link to another site was shown');

$service['spaces'][0]['status'] = 'listed';
$html = $page();
check(strpos($html, 'Your blog is listed.') !== false, 'a listed blog is not shown as listed');
check(strpos($html, 'may leave the list until you say yes again') !== false, 'a change takes the blog down without a warning');
check(strpos($page(), 'the address is not confirmed yet') !== false, 'the owner is not told that the address is unproved');
$listing->apply(array('step' => 'prove', 'space' => 'sp_1'));
check(strpos($page(), 'could not confirm the address') !== false, 'a failed proof looks like a success');
check(get_option('affilio_verification_token') === 'orv_token', 'the site does not serve the line that proves it');
$service['provable'] = true;
$listing->apply(array('step' => 'prove', 'space' => 'sp_1'));
$html = $page();
check(strpos($html, 'Your address is confirmed') !== false && strpos($html, 'value="prove"') === false, 'a proved address still asks for proof');

$listing->apply(array('step' => 'withdraw', 'space' => 'sp_1'));
$html = $page();
check(strpos($html, 'no longer listed') !== false && strpos($html, 'This blog is not listed') !== false && strpos($html, 'name="space" value="sp_1"') !== false, 'the blog cannot be taken down and listed again');

$service['spaces'] = array(array('id' => 'sp_2', 'kind' => 'web.article', 'url' => 'https://other.example/', 'title' => 'Someone else', 'status' => 'listed'));
check(strpos($page(), 'Someone else') === false, 'another blog of the same account is shown as this one');

$service['linked'] = false;
$html = $page();
check(strpos($html, 'Connect your Allagio account first') !== false && strpos($html, '<form') === false, 'a site without an account can ask for a listing');
$service['known'] = false;
check($page() === '', 'a service without listings still shows the offer');

$GLOBALS['http'] = array();
$_REQUEST['_wpnonce'] = 'forged';
$_POST = array('step' => 'save', 'title' => 'Forged');
foreach (array(true, false) as $administrator) {
    $GLOBALS['administrator'] = $administrator;
    $refused = false;
    try {
        $listing->handle();
    } catch (RuntimeException $error) {
        $refused = true;
    }
    check($refused && $GLOBALS['http'] === array(), 'a request without rights or a valid form was sent');
}

echo "A blog is listed only when its owner asks, and can be taken down from the same place.\n";
