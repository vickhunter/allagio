<?php

if (!defined('WP_UNINSTALL_PLUGIN')) {
    exit;
}

function affilio_uninstall_site() {
    global $wpdb;
    foreach (array('affilio_sync_plugin_boxes', 'affilio_setup_scan', 'affilio_retry_removals') as $hook) {
        wp_clear_scheduled_hook($hook);
    }
    $options = $wpdb->get_col($wpdb->prepare(
        "SELECT option_name FROM {$wpdb->options} WHERE option_name LIKE %s OR option_name LIKE %s OR option_name LIKE %s",
        $wpdb->esc_like('affilio_') . '%',
        $wpdb->esc_like('_transient_affilio_') . '%',
        $wpdb->esc_like('_transient_timeout_affilio_') . '%'
    ));
    array_map('delete_option', $options);
    $keys = $wpdb->get_col($wpdb->prepare(
        "SELECT DISTINCT meta_key FROM {$wpdb->postmeta} WHERE meta_key LIKE %s",
        $wpdb->esc_like('_affilio_') . '%'
    ));
    array_map('delete_post_meta_by_key', $keys);
}

if (!is_multisite()) {
    affilio_uninstall_site();
    return;
}

foreach (get_sites(array('fields' => 'ids', 'number' => 0)) as $site_id) {
    switch_to_blog($site_id);
    affilio_uninstall_site();
    restore_current_blog();
}
