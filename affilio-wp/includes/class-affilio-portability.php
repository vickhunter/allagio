<?php

if (class_exists('Affilio_Portability')) {
    return;
}

class Affilio_Portability {
    const META = '_affilio_released_links';
    const HREF = '#(\shref=(["\']))(.*?)\2#i';

    // /go/ links are served by this plugin. Without it they would break, so each
    // one points to the seller's own page until the plugin is back. What was
    // there is saved before each post changes, so an interruption loses nothing.
    public static function release_links() {
        global $wpdb;
        if (!is_object($wpdb)) {
            return;
        }
        self::restore_links();
        $base = rtrim(Affilio_API::resolve_base_url(), '/');
        $ids = $wpdb->get_col($wpdb->prepare(
            "SELECT ID FROM {$wpdb->posts} WHERE post_type NOT IN ('revision', 'attachment') AND post_content LIKE %s",
            '%' . $wpdb->esc_like('/go/') . '%'
        ));
        foreach ($ids as $id) {
            $post = get_post((int) $id);
            if (!$post) {
                continue;
            }
            list($content, $links) = self::release($post->post_content, $base);
            if ($links) {
                update_post_meta($post->ID, self::META, wp_slash($links));
                self::save($post, $content);
            }
        }
    }

    public static function restore_links() {
        global $wpdb;
        if (!is_object($wpdb)) {
            return;
        }
        foreach ($wpdb->get_col($wpdb->prepare("SELECT post_id FROM {$wpdb->postmeta} WHERE meta_key = %s", self::META)) as $id) {
            $post = get_post((int) $id);
            $links = get_post_meta((int) $id, self::META, true);
            if ($post && is_array($links)) {
                self::save($post, self::restore($post->post_content, $links));
            }
            delete_post_meta((int) $id, self::META);
        }
    }

    // Returns the new content and, for each address that was written, the
    // placement of every link to it in reading order. A link the author wrote
    // to the same address is listed as ''.
    public static function release($content, $base) {
        $links = array();
        $content = self::replace_hrefs($content, function ($url) use ($base, &$links) {
            $id = self::local_id($url);
            $target = $id === '' ? $url : self::target($id, $base);
            $links[$target][] = $target === $url ? '' : $id;
            return $target;
        });
        return array($content, array_filter($links, 'array_filter'));
    }

    public static function restore($content, $links) {
        $found = array();
        self::replace_hrefs($content, function ($url) use (&$found) {
            $found[$url] = isset($found[$url]) ? $found[$url] + 1 : 1;
            return $url;
        });
        $seen = array();
        return self::replace_hrefs($content, function ($url) use ($links, $found, &$seen) {
            if (!isset($links[$url])) {
                return $url;
            }
            $ids = $links[$url];
            $position = isset($seen[$url]) ? $seen[$url] : 0;
            $seen[$url] = $position + 1;
            if (count($ids) === $found[$url]) {
                $id = $ids[$position];
            } else {
                $id = $found[$url] < count($ids) && count(array_unique($ids)) === 1 ? $ids[0] : '';
            }
            return $id === '' ? $url : Affilio_Go::local_href($id);
        });
    }

    private static function target($id, $base) {
        $seller = Affilio_Go::cached_fallback($id);
        if ($seller !== '') {
            return html_entity_decode(esc_url($seller), ENT_QUOTES, 'UTF-8');
        }
        return strpos($base, 'https://') === 0 ? $base . '/go/' . $id : Affilio_Go::local_href($id);
    }

    private static function local_id($url) {
        $home = preg_quote(preg_replace('#^https?:#', '', home_url('/go/')), '#');
        return preg_match('#^(?:https?:' . $home . '|/go/)([a-f0-9-]{36})/?$#i', $url, $match) ? $match[1] : '';
    }

    private static function replace_hrefs($content, $change) {
        return (string) preg_replace_callback(self::HREF, function ($match) use ($change) {
            $url = html_entity_decode($match[3], ENT_QUOTES, 'UTF-8');
            $new = $change($url);
            return $new === $url ? $match[0] : $match[1] . esc_url($new) . $match[2];
        }, $content);
    }

    private static function save($post, $content) {
        global $wpdb;
        if ($content === '' || $content === $post->post_content) {
            return;
        }
        $wpdb->update($wpdb->posts, array('post_content' => $content), array('ID' => $post->ID));
        clean_post_cache($post->ID);
    }
}
