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

define('WP_UNINSTALL_PLUGIN', 'affilio-wp/affilio.php');
require dirname(__DIR__) . '/uninstall.php';

$left = array_map('array_keys', $GLOBALS['stored']);
$expected = array('options' => array('blogname', 'my_affilio_notes'), 'postmeta' => array('_thumbnail_id'), 'cron' => array('wp_version_check'));
if ($left !== $expected) {
    fwrite(STDERR, 'left after uninstall: ' . json_encode($left) . "\n");
    exit(1);
}

echo "Deleting the plugin removes its keys, settings, post notes and scheduled jobs, and nothing else.\n";
