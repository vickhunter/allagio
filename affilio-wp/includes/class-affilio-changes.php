<?php

if (class_exists('Affilio_Changes')) {
    return;
}

class Affilio_Changes {
    const CHANGES_META = '_affilio_changes';
    const PROPOSALS_META = '_affilio_proposals';
    const PERMISSIONS_OPTION = 'affilio_agent_permissions';
    const CONTEXT = 40;
    const UNDONE_KEPT = 20;

    public static function types() {
        return array('mark_sponsored', 'add_disclosure', 'link_mention');
    }

    public static function permissions() {
        $stored = get_option(self::PERMISSIONS_OPTION, array());
        $permissions = array();
        foreach (self::types() as $type) {
            $choice = is_array($stored) && isset($stored[$type]) ? $stored[$type] : 'ask';
            $permissions[$type] = self::is_choice($choice) ? $choice : 'ask';
        }
        return $permissions;
    }

    public static function is_choice($choice) {
        return in_array($choice, array('alone', 'ask', 'never'), true);
    }

    public static function unknown_permission() {
        return new WP_Error('affilio_permission', Affilio_Text::t('Unknown permission.', 'Permesso sconosciuto.'), array('status' => 400));
    }

    public static function permission($finding, $permissions) {
        $needed = array($finding['type']);
        if (in_array('', array_column($finding['edits'], 'old'), true)) {
            $needed[] = 'add_disclosure';
        }
        $choices = array_intersect_key($permissions, array_flip($needed));
        foreach (array('never', 'ask') as $choice) {
            if (in_array($choice, $choices, true)) {
                return $choice;
            }
        }
        return 'alone';
    }

    public static function save_permissions($choices) {
        $permissions = self::permissions();
        foreach (is_array($choices) ? $choices : array() as $type => $choice) {
            if (!isset($permissions[$type]) || !self::is_choice($choice)) {
                return self::unknown_permission();
            }
            $permissions[$type] = $choice;
        }
        update_option(self::PERMISSIONS_OPTION, $permissions, false);
        return $permissions;
    }

    public static function content_hash($content) {
        return md5((string) $content);
    }

    public static function preview($content, $edits) {
        return array_map(function ($edit) use ($content) {
            if (strpos($edit['old'], '<a') === 0) {
                return array('before' => $edit['old'], 'after' => $edit['new']);
            }
            $before = Affilio_Audit::plain_text(substr($content, 0, $edit['start']));
            $after = Affilio_Audit::plain_text(substr($content, $edit['start'] + strlen($edit['old'])));
            $before = mb_substr($before, -self::CONTEXT, null, 'UTF-8') . self::gap(substr($content, 0, $edit['start']), -1);
            $after = self::gap(substr($content, $edit['start'] + strlen($edit['old'])), 0) . mb_substr($after, 0, self::CONTEXT, 'UTF-8');
            return array(
                'before' => trim($before . self::readable($edit['old']) . $after),
                'after' => trim($before . self::readable($edit['new']) . $after),
            );
        }, $edits);
    }

    private static function gap($html, $edge) {
        return preg_match('/[\s<>]/', substr($html, $edge, 1)) ? ' ' : '';
    }

    private static function readable($html) {
        return Affilio_Audit::plain_text(preg_replace('#<a href="([^"]*)"[^>]*>(.*?)</a>#s', '$2 ($1)', $html));
    }

    public static function apply($post, $finding, $via) {
        $content = (string) $post->post_content;
        $edits = $finding['edits'];
        usort($edits, function ($a, $b) {
            return $a['start'] - $b['start'];
        });
        $shift = 0;
        $recorded = array();
        $updated = $content;
        foreach ($edits as $edit) {
            $start = $edit['start'] + $shift;
            if (substr($updated, $start, strlen($edit['old'])) !== $edit['old']) {
                return self::conflict();
            }
            $updated = substr_replace($updated, $edit['new'], $start, strlen($edit['old']));
            $shift += strlen($edit['new']) - strlen($edit['old']);
            $recorded[] = array('start' => $start, 'old' => $edit['old'], 'new' => $edit['new']);
        }
        foreach ($recorded as $index => $edit) {
            $recorded[$index]['before'] = self::context_before($updated, $edit['start']);
            $recorded[$index]['after'] = self::context_after($updated, $edit['start'] + strlen($edit['new']));
        }
        if (get_post_meta($post->ID, Affilio_Audit::PRICES_CHECKED_META, true) === '') {
            update_post_meta($post->ID, Affilio_Audit::PRICES_CHECKED_META, gmdate('Y-m-d', Affilio_Audit::prices_checked_at($post)));
        }
        $saved = self::save($post->ID, $updated);
        if (is_wp_error($saved)) {
            return $saved;
        }
        $change = array(
            'id' => substr(md5(wp_generate_uuid4()), 0, 12),
            'key' => $finding['key'],
            'type' => $finding['type'],
            'title' => $finding['title'],
            'at' => time(),
            'by' => get_current_user_id(),
            'via' => $via,
            'agent' => $via === 'agent' ? Affilio_Agents::current_name() : '',
            'hash' => self::content_hash($updated),
            'edits' => $recorded,
            'undone_at' => 0,
        );
        $changes = self::all($post->ID);
        $changes[] = $change;
        self::store($post->ID, $changes);
        self::drop_proposal($post->ID, $finding['key']);
        return $change;
    }

    public static function undo($post, $change_id) {
        $changes = self::all($post->ID);
        $position = null;
        foreach ($changes as $index => $change) {
            if ($change['id'] === $change_id && !$change['undone_at']) {
                $position = $index;
            }
        }
        if ($position === null) {
            return new WP_Error('affilio_change', Affilio_Text::t('This change was already undone.', 'Questa modifica è già stata annullata.'), array('status' => 404));
        }
        $content = (string) $post->post_content;
        $spans = self::locate($content, $changes[$position]);
        if ($spans === null) {
            return new WP_Error('affilio_conflict', Affilio_Text::t(
                'This part of the post was edited after the change, so nothing was undone. If you made a later change here, undo that one first.',
                'Questa parte dell\'articolo è stata modificata dopo, quindi non è stato annullato nulla. Se hai fatto un\'altra modifica qui, annulla prima quella.'
            ), array('status' => 409));
        }
        usort($spans, function ($a, $b) {
            return $b['start'] - $a['start'];
        });
        foreach ($spans as $span) {
            $content = substr_replace($content, $span['old'], $span['start'], $span['length']);
        }
        $saved = self::save($post->ID, $content);
        if (is_wp_error($saved)) {
            return $saved;
        }
        $changes[$position]['undone_at'] = time();
        self::store($post->ID, $changes);
        return $changes[$position];
    }

    private static function locate($content, $change) {
        if (self::content_hash($content) === $change['hash']) {
            return array_map(function ($edit) {
                return array('start' => $edit['start'], 'length' => strlen($edit['new']), 'old' => $edit['old']);
            }, $change['edits']);
        }
        $groups = array();
        foreach ($change['edits'] as $edit) {
            $groups[$edit['new']][] = $edit;
        }
        $spans = array();
        foreach ($groups as $new => $edits) {
            $needle = (string) $new;
            $positions = self::positions($content, $needle);
            if (count($positions) !== count($edits)) {
                $positions = array();
                foreach ($edits as $edit) {
                    $around = self::positions($content, $edit['before'] . $needle . $edit['after']);
                    if (count($around) !== 1) {
                        return null;
                    }
                    $positions[] = $around[0] + strlen($edit['before']);
                }
            }
            foreach ($edits as $index => $edit) {
                $spans[] = array('start' => $positions[$index], 'length' => strlen($needle), 'old' => $edit['old']);
            }
        }
        return $spans;
    }

    private static function positions($content, $needle) {
        $positions = array();
        $offset = 0;
        while ($needle !== '' && ($found = strpos($content, $needle, $offset)) !== false) {
            $positions[] = $found;
            $offset = $found + strlen($needle);
        }
        return $positions;
    }

    public static function all($post_id) {
        $changes = get_post_meta($post_id, self::CHANGES_META, true);
        return is_array($changes) ? $changes : array();
    }

    public static function active($post_id) {
        return array_values(array_filter(self::all($post_id), function ($change) {
            return !$change['undone_at'];
        }));
    }

    private static function store($post_id, $changes) {
        $undone = count(array_filter($changes, function ($change) {
            return (bool) $change['undone_at'];
        }));
        $changes = array_values(array_filter($changes, function ($change) use (&$undone) {
            return !$change['undone_at'] || $undone-- <= self::UNDONE_KEPT;
        }));
        update_post_meta($post_id, self::CHANGES_META, wp_slash($changes));
    }

    public static function proposals($post_id) {
        $proposals = get_post_meta($post_id, self::PROPOSALS_META, true);
        return is_array($proposals) ? $proposals : array();
    }

    public static function propose($post_id, $key, $reason) {
        $proposals = self::proposals($post_id);
        $proposals[$key] = array('reason' => $reason, 'at' => time(), 'by' => get_current_user_id(), 'agent' => Affilio_Agents::current_name());
        update_post_meta($post_id, self::PROPOSALS_META, wp_slash($proposals));
    }

    public static function drop_proposal($post_id, $key) {
        $proposals = self::proposals($post_id);
        if (!isset($proposals[$key])) {
            return;
        }
        unset($proposals[$key]);
        if ($proposals) {
            update_post_meta($post_id, self::PROPOSALS_META, wp_slash($proposals));
        } else {
            delete_post_meta($post_id, self::PROPOSALS_META);
        }
    }

    public static function live_proposals($post_id, $findings) {
        $proposals = self::proposals($post_id);
        foreach (array_diff(array_keys($proposals), array_column($findings, 'key')) as $key) {
            self::drop_proposal($post_id, $key);
            unset($proposals[$key]);
        }
        return $proposals;
    }

    public static function conflict() {
        return new WP_Error('affilio_conflict', Affilio_Text::t('The post changed in the meantime. Look at the change again.', 'L\'articolo è cambiato nel frattempo. Rivedi la modifica.'), array('status' => 409));
    }

    // The edits are escaped when they are built, and the rest is already stored.
    // Filtering again would strip markup that a higher role put in the post.
    private static function save($post_id, $content) {
        $filtered = has_filter('content_save_pre', 'wp_filter_post_kses') !== false;
        if ($filtered) {
            kses_remove_filters();
        }
        try {
            return wp_update_post(array('ID' => $post_id, 'post_content' => wp_slash($content)), true);
        } finally {
            if ($filtered) {
                kses_init_filters();
            }
        }
    }

    private static function context_before($content, $start) {
        $from = max(0, $start - self::CONTEXT);
        return self::trim_utf8(substr($content, $from, $start - $from), true);
    }

    private static function context_after($content, $start) {
        return self::trim_utf8(substr($content, $start, self::CONTEXT), false);
    }

    private static function trim_utf8($text, $leading) {
        while ($text !== '' && !mb_check_encoding($text, 'UTF-8')) {
            $text = $leading ? substr($text, 1) : substr($text, 0, -1);
        }
        return $text;
    }
}
