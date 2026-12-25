<?php

if (class_exists('Affilio_Improve')) {
    return;
}

class Affilio_Improve {
    const PAGE_SIZE = 20;

    public function register_menu() {
        add_submenu_page('affilio', Affilio_Text::t('Improve posts', 'Migliora articoli'), Affilio_Text::t('Improve posts', 'Migliora articoli'), 'edit_posts', 'affilio-improve', array($this, 'render'), 1);
    }

    public function render() {
        echo '<div class="wrap allagio-studio"><h1>' . esc_html(Affilio_Text::t('Improve posts', 'Migliora articoli')) . '</h1><div id="allagio-improve"></div></div>';
    }

    public function enqueue_assets($hook) {
        if (strpos((string) $hook, 'affilio-improve') === false) {
            return;
        }
        wp_enqueue_style('allagio-studio', AFFILIO_PLUGIN_URL . 'admin/css/allagio-studio.css', array('wp-components'), AFFILIO_VERSION);
        wp_enqueue_script('allagio-improve', AFFILIO_PLUGIN_URL . 'admin/build/improve.js', array('wp-element', 'wp-components', 'wp-api-fetch'), AFFILIO_VERSION, true);
        wp_localize_script('allagio-improve', 'AllagioStudio', array(
            'locale' => function_exists('get_user_locale') ? get_user_locale() : get_locale(),
            'canManage' => current_user_can('manage_options'),
        ));
    }

    public function enqueue_editor_assets() {
        if (!current_user_can('edit_posts')) {
            return;
        }
        wp_enqueue_script('allagio-editor-checks', AFFILIO_PLUGIN_URL . 'admin/build/editor-checks.js', array('wp-plugins', 'wp-editor', 'wp-element', 'wp-components', 'wp-data', 'wp-api-fetch'), AFFILIO_VERSION, true);
        wp_localize_script('allagio-editor-checks', 'AllagioStudio', array(
            'locale' => function_exists('get_user_locale') ? get_user_locale() : get_locale(),
            'improveUrl' => admin_url('admin.php?page=affilio-improve'),
        ));
    }

    public function register_routes() {
        $read = array($this, 'can_edit_posts');
        $change = array($this, 'can_change_post');
        $manage = array($this, 'can_manage');
        register_rest_route('affilio/v1', '/improve', array('methods' => 'GET', 'callback' => array($this, 'index'), 'permission_callback' => $read));
        register_rest_route('affilio/v1', '/improve/(?P<id>\d+)', array('methods' => 'GET', 'callback' => array($this, 'show'), 'permission_callback' => array($this, 'can_edit_post')));
        foreach (array('apply', 'undo', 'dismiss') as $action) {
            register_rest_route('affilio/v1', '/improve/(?P<id>\d+)/' . $action, array('methods' => 'POST', 'callback' => array($this, $action), 'permission_callback' => $change));
        }
        register_rest_route('affilio/v1', '/improve/settings', array(
            array('methods' => 'GET', 'callback' => array($this, 'settings'), 'permission_callback' => $manage),
            array('methods' => 'POST', 'callback' => array($this, 'save_settings'), 'permission_callback' => array($this, 'can_change_settings')),
        ));
    }

    public function can_edit_posts() {
        return current_user_can('edit_posts');
    }

    public function can_edit_post($request) {
        return current_user_can('edit_post', (int) $request->get_param('id'));
    }

    public function can_manage() {
        return current_user_can('manage_options');
    }

    public function can_change_post($request) {
        return $this->can_edit_post($request) ? self::require_person() : false;
    }

    public function can_change_settings() {
        return $this->can_manage() ? self::require_person() : false;
    }

    // An agent signs in with an application password. A person has a browser session.
    public static function require_person() {
        if (rest_get_authenticated_app_password() === null && wp_get_session_token() !== '') {
            return true;
        }
        return new WP_Error('affilio_person', Affilio_Text::t('A person has to do this from the WordPress admin.', 'Questo passaggio spetta a una persona, dalla bacheca di WordPress.'), array('status' => 403));
    }

    public static function posts($page, $waiting = false) {
        $query = array(
            'post_type' => array('post', 'page'),
            'post_status' => array('publish', 'future', 'draft', 'pending', 'private'),
            'posts_per_page' => self::PAGE_SIZE,
            'offset' => (max(1, (int) $page) - 1) * self::PAGE_SIZE,
            'orderby' => 'date',
            'order' => 'DESC',
        );
        if (!current_user_can('edit_others_posts')) {
            $query['author'] = get_current_user_id();
        }
        if ($waiting) {
            $query['meta_key'] = Affilio_Changes::PROPOSALS_META;
        }
        return get_posts($query);
    }

    public function index($request) {
        $waiting = (bool) $request->get_param('waiting');
        $posts = self::posts($request->get_param('page'), $waiting);
        $rows = array();
        foreach ($posts as $post) {
            if (!current_user_can('edit_post', $post->ID)) {
                continue;
            }
            $row = self::describe($post);
            if (!$waiting || array_filter(array_column($row['findings'], 'proposed'))) {
                $rows[] = $row;
            }
        }
        return rest_ensure_response(array('posts' => $rows, 'more' => count($posts) === self::PAGE_SIZE));
    }

    public function show($request) {
        $post = get_post((int) $request->get_param('id'));
        return $post ? rest_ensure_response(self::describe($post)) : self::missing();
    }

    public static function describe($post) {
        $findings = Affilio_Audit::findings($post);
        $proposals = Affilio_Changes::live_proposals($post->ID, $findings);
        $findings = array_map(function ($finding) use ($post, $proposals) {
            $proposal = isset($proposals[$finding['key']]) ? $proposals[$finding['key']] : null;
            return array(
                'key' => $finding['key'],
                'type' => $finding['type'],
                'title' => $finding['title'],
                'detail' => $finding['detail'],
                'preview' => Affilio_Changes::preview((string) $post->post_content, $finding['edits']),
                'proposed' => $proposal ? array('reason' => $proposal['reason'], 'agent' => isset($proposal['agent']) ? $proposal['agent'] : '') : null,
            );
        }, $findings);
        return array(
            'id' => (int) $post->ID,
            'title' => html_entity_decode((string) get_the_title($post), ENT_QUOTES | ENT_HTML5, 'UTF-8'),
            'status' => $post->post_status,
            'edit_url' => admin_url('post.php?post=' . (int) $post->ID . '&action=edit'),
            'claims' => get_post_meta($post->ID, Affilio_Writer::CLAIMS_META, true) ?: null,
            'hash' => Affilio_Changes::content_hash($post->post_content),
            'findings' => $findings,
            'changes' => array_map(function ($change) {
                return array(
                    'id' => $change['id'],
                    'title' => $change['title'],
                    'at' => gmdate('c', $change['at']),
                    'via' => $change['via'],
                    'agent' => isset($change['agent']) ? $change['agent'] : '',
                );
            }, array_reverse(Affilio_Changes::active($post->ID))),
        );
    }

    public function apply($request) {
        $post = get_post((int) $request->get_param('id'));
        if (!$post) {
            return self::missing();
        }
        if ((string) $request->get_param('hash') !== Affilio_Changes::content_hash($post->post_content)) {
            return Affilio_Changes::conflict();
        }
        $finding = Affilio_Audit::finding($post, (string) $request->get_param('key'));
        if (!$finding) {
            return Affilio_Changes::conflict();
        }
        if ($finding['type'] === 'stale_prices') {
            update_post_meta($post->ID, Affilio_Audit::PRICES_CHECKED_META, gmdate('Y-m-d'));
            return $this->show($request);
        }
        if (!$finding['edits']) {
            return Affilio_Changes::conflict();
        }
        $result = Affilio_Changes::apply($post, $finding, 'person');
        return is_wp_error($result) ? $result : $this->show($request);
    }

    public function undo($request) {
        $post = get_post((int) $request->get_param('id'));
        if (!$post) {
            return self::missing();
        }
        $result = Affilio_Changes::undo($post, (string) $request->get_param('change'));
        return is_wp_error($result) ? $result : $this->show($request);
    }

    public function dismiss($request) {
        $post = get_post((int) $request->get_param('id'));
        if (!$post) {
            return self::missing();
        }
        $finding = Affilio_Audit::finding($post, (string) $request->get_param('key'));
        if ($finding) {
            $ignored = get_post_meta($post->ID, Affilio_Audit::IGNORED_META, true);
            $ignored = is_array($ignored) ? $ignored : array();
            $ignored[] = $finding['key'];
            update_post_meta($post->ID, Affilio_Audit::IGNORED_META, $ignored);
            Affilio_Changes::drop_proposal($post->ID, $finding['key']);
        }
        return $this->show($request);
    }

    public function settings() {
        return rest_ensure_response(array(
            'partners' => Affilio_Relationships::all(),
            'permissions' => Affilio_Changes::permissions(),
            'agents' => Affilio_Agents::all(),
        ));
    }

    public function save_settings($request) {
        $payload = $request->get_json_params();
        $payload = is_array($payload) ? $payload : array();
        if (isset($payload['partners'])) {
            $saved = Affilio_Relationships::save($payload['partners']);
            if (is_wp_error($saved)) {
                return $saved;
            }
        }
        if (isset($payload['agents'])) {
            $saved = Affilio_Agents::save($payload['agents']);
            if (is_wp_error($saved)) {
                return $saved;
            }
        }
        if (isset($payload['permissions'])) {
            $saved = Affilio_Changes::save_permissions($payload['permissions']);
            if (is_wp_error($saved)) {
                return $saved;
            }
        }
        return $this->settings();
    }

    private static function missing() {
        return new WP_Error('affilio_not_found', Affilio_Text::t('Post not found.', 'Articolo non trovato.'), array('status' => 404));
    }
}
