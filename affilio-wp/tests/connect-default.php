<?php

require __DIR__ . '/bootstrap.php';
require dirname(__DIR__) . '/affilio.php';
affilio_init();

$GLOBALS['register_code'] = 503;
add_filter('pre_http_request', function ($pre, $args, $url) {
    if (substr($url, -7) === '/health') {
        return array('response' => array('code' => 200), 'body' => '{"site_installation_registration":true}');
    }
    if (substr($url, -15) === '/sites/register') {
        return array('response' => array('code' => $GLOBALS['register_code']), 'body' => '{"site_id":"site","api_key":"issued-key"}');
    }
    return array('response' => array('code' => 200), 'body' => '[]');
}, 10, 3);

$api = new Affilio_API();
$setup = new Affilio_Onboarding($api);
$setup->status();
check(is_wp_error($api->request('POST', '/scan/single', array('title' => 'Draft', 'content' => 'Private'))), 'a post was sent before Connect');
check($GLOBALS['http'] === array(), 'Allagio was contacted before Connect');

check(is_wp_error($setup->connect()), 'a refused registration was treated as connected');
check(Affilio_API::resolve_base_url() === '', 'a failed connection kept the address');

$GLOBALS['register_code'] = 200;
$GLOBALS['http'] = array();
$state = $setup->connect();
check(!is_wp_error($state) && $state['connection']['connected'], 'Connect needed an address');
check(Affilio_API::resolve_base_url() === 'https://allagio.dev/v1', 'the connected address was not saved');
foreach ($GLOBALS['http'] as $call) {
    check(strpos($call['url'], 'https://allagio.dev/v1/') === 0, 'Connect contacted ' . $call['url']);
}

$GLOBALS['options']['affilio_api_url_override'] = '';
$GLOBALS['http'] = array();
check(is_wp_error($api->request('GET', '/articles')) && $GLOBALS['http'] === array(), 'clearing the address did not stop requests');

$GLOBALS['options'] = array('affilio_api_url_override' => 'https://own.example/v1');
$GLOBALS['http'] = array();
$setup->connect();
check($GLOBALS['http'] !== array(), 'the configured service was not contacted');
foreach ($GLOBALS['http'] as $call) {
    check(strpos($call['url'], 'https://own.example/v1/') === 0, 'the default replaced a configured service');
}

$GLOBALS['options'] = array();
$GLOBALS['http'] = array();
foreach (array('http://127.0.0.1:18871', 'http://localhost:8888', 'http://192.168.1.4', 'http://[::1]', 'https://blog.local', 'https://blog.test') as $url) {
    $GLOBALS['home_url'] = $url;
    $refused = $setup->connect();
    check(is_wp_error($refused) && $refused->get_error_data()['status'] === 400, $url . ' could connect to the public service');
}
check($GLOBALS['http'] === array(), 'a local site contacted the public service');
$GLOBALS['options'] = array('affilio_api_url_override' => 'http://127.0.0.1:8080/v1');
$setup->connect();
check($GLOBALS['http'] !== array(), 'a local site could not use a local service');
unset($GLOBALS['home_url']);

echo "Connect works without an address, and nothing is sent before it.\n";
