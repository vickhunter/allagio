<?php

if (class_exists('Affilio_Portability')) {
    return;
}

class Affilio_Portability {
    const OPTION = 'affilio_portable_posts';

    // /go/ links are served by this plugin. Without it they would break, so the
    // posts point to the same placement on the service until the plugin is back.
    public static function release_links() {
        global $wpdb;
        $base = rtrim(Affilio_API::resolve_base_url(), '/');
        if (!is_object($wpdb) || strpos($base, 'https://') !== 0) {
            return;
        }
        $ids = $wpdb->get_col($wpdb->prepare(
            "SELECT ID FROM {$wpdb->posts} WHERE post_type NOT IN ('revision', 'attachment') AND post_content LIKE %s",
            '%' . $wpdb->esc_like('/go/') . '%'
        ));
        $released = array();
        foreach ($ids as $id) {
            if (self::rewrite((int) $id, function ($content) use ($base) {
                return self::to_service($content, $base);
            })) {
                $released[] = (int) $id;
            }
        }
        if ($released) {
            $previous = get_option(self::OPTION, array());
            update_option(self::OPTION, array_values(array_unique(array_merge(is_array($previous) ? $previous : array(), $released))), false);
        }
    }

    public static function restore_links() {
        $ids = get_option(self::OPTION, array());
        $base = rtrim(Affilio_API::resolve_base_url(), '/');
        if (!is_array($ids) || !$ids || $base === '') {
            return;
        }
        foreach ($ids as $id) {
            self::rewrite((int) $id, function ($content) use ($base) {
                return self::to_site($content, $base);
            });
        }
        delete_option(self::OPTION);
    }

    public static function to_service($content, $base) {
        $home = preg_quote(preg_replace('#^https?:#', '', home_url('/go/')), '#');
        return (string) preg_replace('#(href=["\'])(?:https?:' . $home . '|/go/)([a-f0-9-]{36})/?(?=["\'])#i', '${1}' . $base . '/go/${2}', $content);
    }

    public static function to_site($content, $base) {
        return (string) preg_replace('#(href=["\'])' . preg_quote($base . '/go/', '#') . '([a-f0-9-]{36})(?=["\'])#i', '${1}' . home_url('/go/') . '${2}', $content);
    }

    private static function rewrite($id, $change) {
        global $wpdb;
        $post = get_post($id);
        if (!$post) {
            return false;
        }
        $content = $change($post->post_content);
        if ($content === '' || $content === $post->post_content) {
            return false;
        }
        $wpdb->update($wpdb->posts, array('post_content' => $content), array('ID' => $id));
        clean_post_cache($id);
        return true;
    }
}
