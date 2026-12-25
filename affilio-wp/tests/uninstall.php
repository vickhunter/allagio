<?php

$GLOBALS['stored'] = array(
    'options' => array('affilio_api_key' => 1, 'affilio_relationships' => 1, '_transient_affilio_notice' => 1, '_transient_timeout_affilio_notice' => 1, 'blogname' => 1, 'my_affilio_notes' => 1),
    'postmeta' => array('_affilio_claims' => 1, '_affilio_released_links' => 1, '_thumbnail_id' => 1),
    'cron' => array('affilio_sync_plugin_boxes' => 1, 'affilio_setup_scan' => 1, 'affilio_retry_removals' => 1, 'wp_version_check' => 1),
);

$GLOBALS['wpdb'] = new class {
    public $options = 'options';
    public $postmeta = 'postmeta';

    public function esc_like($text) { return addcslashes($text, '_%\\'); }

    public function prepare($query, ...$patterns) { return array($query, $patterns); }

    public function get_col($prepared) {
        list($query, $patterns) = $prepared;
        $table = strpos($query, 'FROM options') !== false ? 'options' : 'postmeta';
        return array_values(array_filter(array_keys($GLOBALS['stored'][$table]), function ($name) use ($patterns) {
            foreach ($patterns as $pattern) {
                if (strpos($name, stripslashes(rtrim($pattern, '%'))) === 0) {
                    return true;
                }
            }
            return false;
        }));
    }
};

function is_multisite() { return false; }
function delete_option($name) { unset($GLOBALS['stored']['options'][$name]); }
function delete_post_meta_by_key($key) { unset($GLOBALS['stored']['postmeta'][$key]); }
function wp_clear_scheduled_hook($hook) { unset($GLOBALS['stored']['cron'][$hook]); }

function get_option($name, $default = false) { return $GLOBALS['stored']['options'][$name] ?? $default; }

function check_left($expected, $message) {
    $left = array_map('array_keys', $GLOBALS['stored']);
    if ($left !== $expected) {
        fwrite(STDERR, $message . ': ' . json_encode($left) . "\n");
        exit(1);
    }
}

$connected = $GLOBALS['stored'];

define('WP_UNINSTALL_PLUGIN', 'affilio-wp/affilio.php');
require dirname(__DIR__) . '/uninstall.php';
check_left(array(
    'options' => array('affilio_api_key', 'blogname', 'my_affilio_notes'),
    'postmeta' => array('_affilio_released_links', '_thumbnail_id'),
    'cron' => array('wp_version_check'),
), 'the connection was not kept alone');

$everything = array('options' => array('blogname', 'my_affilio_notes'), 'postmeta' => array('_thumbnail_id'), 'cron' => array('wp_version_check'));
$GLOBALS['stored'] = $connected;
$GLOBALS['stored']['options']['affilio_forget_connection'] = '1';
affilio_uninstall_site();
check_left($everything, 'the connection was kept against the choice');

$GLOBALS['stored'] = $connected;
$GLOBALS['stored']['options']['affilio_api_key'] = '';
affilio_uninstall_site();
check_left($everything, 'a site that never connected kept something');

echo "Deleting the plugin keeps only the connection, or nothing if the owner chose so.\n";
