<?php

if (!defined('WP_UNINSTALL_PLUGIN')) {
    exit;
}

function affilio_kept_connection() {
    if (get_option('affilio_forget_connection', '') === '1' || (string) get_option('affilio_api_key', '') === '') {
        return array();
    }
    return array(
        'affilio_api_key',
        'affilio_plugin_key',
        'affilio_site_id',
        'affilio_installation_key',
        'affilio_verification_token',
        'affilio_api_url_override',
        'affilio_go_fallbacks',
        'affilio_box_index',
        'affilio_removal_queue',
        '_affilio_released_links',
    );
}

function affilio_uninstall_site() {
    global $wpdb;
    $kept = affilio_kept_connection();
    foreach (array('affilio_sync_plugin_boxes', 'affilio_setup_scan', 'affilio_retry_removals') as $hook) {
        wp_clear_scheduled_hook($hook);
    }
    $options = $wpdb->get_col($wpdb->prepare(
        "SELECT option_name FROM {$wpdb->options} WHERE option_name LIKE %s OR option_name LIKE %s OR option_name LIKE %s",
        $wpdb->esc_like('affilio_') . '%',
        $wpdb->esc_like('_transient_affilio_') . '%',
        $wpdb->esc_like('_transient_timeout_affilio_') . '%'
    ));
    array_map('delete_option', array_diff($options, $kept));
    $keys = $wpdb->get_col($wpdb->prepare(
        "SELECT DISTINCT meta_key FROM {$wpdb->postmeta} WHERE meta_key LIKE %s",
        $wpdb->esc_like('_affilio_') . '%'
    ));
    array_map('delete_post_meta_by_key', array_diff($keys, $kept));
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
