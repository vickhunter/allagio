<?php

if (class_exists('Affilio_Abilities')) {
    return;
}

class Affilio_Abilities {
    public function register_category() {
        wp_register_ability_category('allagio', array(
            'label' => 'Allagio',
            'description' => 'Find and fix paid links, disclosures, and old prices in posts.',
        ));
    }

    public function register() {
        $post_id = array('type' => 'integer', 'minimum' => 1, 'description' => 'The post to work on.');
        $this->ability('allagio/list-posts-to-improve', array(
            'label' => 'List posts to improve',
            'description' => 'Lists posts with unmarked paid links, missing disclosures, old prices, or unlinked partners. Returns 20 posts at most and says if there are more pages.',
            'input_schema' => self::input(array('page' => array('type' => 'integer', 'minimum' => 1, 'default' => 1)), array()),
            'execute_callback' => array($this, 'list_posts'),
            'permission_callback' => array($this, 'can_edit_posts'),
        ), true);
        $this->ability('allagio/check-post', array(
            'label' => 'Check a post',
            'description' => 'Returns what can be improved in one post, with a preview of each change and the keys that propose-change needs.',
            'input_schema' => self::input(array('post_id' => $post_id), array('post_id')),
            'execute_callback' => array($this, 'check_post'),
            'permission_callback' => array($this, 'can_edit_post'),
        ), true);
        $this->ability('allagio/propose-change', array(
            'label' => 'Propose a change',
            'description' => 'Proposes one change found by check-post. The site owner decides whether it is applied at once, waits for a person, or is refused. The status in the answer says which. A waiting change can be approved only by a person in WordPress.',
            'input_schema' => self::input(array(
                'post_id' => $post_id,
                'key' => array('type' => 'string', 'description' => 'The key of the finding, from check-post.'),
                'reason' => array('type' => 'string', 'maxLength' => 300, 'description' => 'Why this helps the reader. Shown to the person who decides.'),
            ), array('post_id', 'key')),
            'execute_callback' => array($this, 'propose_change'),
            'permission_callback' => array($this, 'can_edit_post'),
        ), false);
    }

    private function ability($name, $args, $readonly) {
        wp_register_ability($name, array_merge($args, array(
            'category' => 'allagio',
            'output_schema' => array('type' => 'object'),
            'meta' => array(
                'show_in_rest' => true,
                'mcp' => array('public' => true),
                'annotations' => array('readonly' => $readonly, 'destructive' => false, 'idempotent' => $readonly),
            ),
        )));
    }

    private static function input($properties, $required) {
        $schema = array('type' => 'object', 'properties' => $properties, 'additionalProperties' => false);
        if ($required) {
            $schema['required'] = $required;
        } else {
            $schema['default'] = array();
        }
        return $schema;
    }

    public function can_edit_posts() {
        return current_user_can('edit_posts');
    }

    public function can_edit_post($input) {
        return current_user_can('edit_post', isset($input['post_id']) ? (int) $input['post_id'] : 0);
    }

    public function list_posts($input) {
        $posts = Affilio_Improve::posts(isset($input['page']) ? $input['page'] : 1);
        $rows = array();
        foreach ($posts as $post) {
            $findings = current_user_can('edit_post', $post->ID) ? Affilio_Audit::findings($post) : array();
            if ($findings) {
                $rows[] = array(
                    'post_id' => (int) $post->ID,
                    'title' => get_the_title($post),
                    'status' => $post->post_status,
                    'findings' => array_column($findings, 'title'),
                );
            }
        }
        return array('posts' => $rows, 'more' => count($posts) === Affilio_Improve::PAGE_SIZE);
    }

    public function check_post($input) {
        $post = get_post((int) $input['post_id']);
        $description = Affilio_Improve::describe($post);
        return array(
            'post_id' => $description['id'],
            'title' => $description['title'],
            'status' => $description['status'],
            'findings' => $description['findings'],
            'permissions' => Affilio_Agents::permissions(Affilio_Agents::current()),
        );
    }

    public function propose_change($input) {
        $post = get_post((int) $input['post_id']);
        $finding = Affilio_Audit::finding($post, (string) $input['key']);
        if (!$finding || !$finding['edits']) {
            return array('status' => 'refused', 'message' => 'There is no such change for this post. Call check-post again.');
        }
        $choice = Affilio_Changes::permission($finding, Affilio_Agents::permissions(Affilio_Agents::current()));
        if ($choice === 'never') {
            return array('status' => 'refused', 'message' => 'The site owner does not allow you to make this kind of change.');
        }
        if ($choice === 'alone') {
            $change = Affilio_Changes::apply($post, $finding, 'agent');
            return is_wp_error($change)
                ? array('status' => 'refused', 'message' => $change->get_error_message())
                : array('status' => 'applied', 'message' => 'The change was made. A person can undo it in WordPress.');
        }
        Affilio_Changes::propose($post->ID, $finding['key'], sanitize_text_field(isset($input['reason']) ? $input['reason'] : ''));
        return array('status' => 'waiting', 'message' => 'A person has to approve this in WordPress, under Allagio, Improve posts.');
    }
}
