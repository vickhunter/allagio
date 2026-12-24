<?php

require_once __DIR__ . '/bootstrap.php';

$GLOBALS['meta'] = array();
$GLOBALS['store_posts'] = true;
$GLOBALS['app_password'] = null;
$GLOBALS['session_token'] = 'browser-session';

function get_post_meta($id, $key, $single = false) { return isset($GLOBALS['meta'][$id][$key]) ? $GLOBALS['meta'][$id][$key] : ''; }
function update_post_meta($id, $key, $value) { $GLOBALS['meta'][$id][$key] = studio_unslash($value); return true; }
function delete_post_meta($id, $key) { unset($GLOBALS['meta'][$id][$key]); return true; }
function studio_unslash($value) { return is_array($value) ? array_map('studio_unslash', $value) : (is_string($value) ? stripslashes($value) : $value); }
function get_current_user_id() { return 1; }
function wp_generate_uuid4() { static $count = 0; return 'uuid-' . (++$count); }
function has_filter($name, $callback = false) { return false; }
function get_the_title($post) { return $post->post_title; }
function get_post_status($id) { return get_post($id)->post_status; }
function rest_get_authenticated_app_password() { return $GLOBALS['app_password']; }
function wp_get_session_token() { return $GLOBALS['session_token']; }
function wp_remote_retrieve_header($response, $name) { return isset($response['headers'][$name]) ? $response['headers'][$name] : ''; }
function wp_check_invalid_utf8($text, $strip = false) { return $text; }

foreach (array('api', 'inserter', 'distribution', 'text', 'relationships', 'audit', 'changes', 'improve', 'writer', 'abilities', 'patterns', 'portability') as $name) {
    require_once dirname(__DIR__) . '/includes/class-affilio-' . $name . '.php';
}

function studio_post($content, $values = array()) {
    static $id = 0;
    $post = (object) array_merge(array(
        'ID' => ++$id,
        'post_title' => 'Post ' . $id,
        'post_content' => $content,
        'post_status' => 'publish',
        'post_modified_gmt' => gmdate('Y-m-d H:i:s'),
    ), $values);
    $GLOBALS['posts'][] = $post;
    return $post;
}

function studio_partner($values) {
    return array_merge(array('id' => 'partner00001', 'name' => 'Semrush', 'type' => 'affiliate', 'url' => 'https://semrush.sjv.io/abc', 'domain' => 'semrush.com', 'note' => ''), $values);
}

function studio_types($post) {
    return array_column(Affilio_Audit::findings($post), 'type');
}

function studio_finding($post, $type) {
    foreach (Affilio_Audit::findings($post) as $finding) {
        if ($finding['type'] === $type) {
            return $finding;
        }
    }
    return null;
}
