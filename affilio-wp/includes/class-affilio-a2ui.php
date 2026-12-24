<?php

require_once __DIR__ . '/class-affilio-text.php';

/** Closed, single-message Allagio catalog. The payload never supplies DOM attributes or markup. */
final class Affilio_A2UI {
    const MEDIA_TYPE = 'application/a2ui+json';
    const SPONSORED = 'a2ui://allagio/sponsored-placement/v1';

    // Compare exact node types and bindings, independent of JSON object key order.
    // Only traverse the trusted template, so cycles/extra nodes cannot expand the tree.
    private static function matches($value, $template) {
        if (!is_array($template)) {
            return $value === $template;
        }
        if (!is_array($value) || count($value) !== count($template)) {
            return false;
        }
        foreach ($template as $key => $expected) {
            if (!isset($value[$key]) || !self::matches($value[$key], $expected)) {
                return false;
            }
        }
        return true;
    }

    private static function id_ok($id) {
        return is_string($id) && preg_match('/\A[a-zA-Z0-9_-]{1,128}\z/', $id);
    }

    private static function url_ok($url) {
        return is_string($url) && preg_match('#\Ahttps?://#i', $url)
            && filter_var($url, FILTER_VALIDATE_URL) !== false
            && !isset(parse_url($url)['user']) && strpos($url, '\\') === false;
    }

    public static function validated_surface($placement, $id) {
        if (!isset($placement['a2ui_surface'])
            || (array_key_exists('a2ui_content_type', $placement) && $placement['a2ui_content_type'] !== self::MEDIA_TYPE)) {
            return null;
        }
        $message = $placement['a2ui_surface'];
        if (is_string($message)) {
            $message = json_decode($message, true, 16);
        }
        if (!is_array($message) || count($message) !== 2 || ($message['version'] ?? null) !== '1.0') {
            return null;
        }
        $surface = $message['createSurface'] ?? null;
        if (!is_array($surface) || count($surface) !== 4 || ($surface['catalogId'] ?? null) !== self::SPONSORED
            || !self::id_ok($surface['surfaceId'] ?? null)) {
            return null;
        }
        $template = json_decode(file_get_contents(__DIR__ . '/sponsored-components.json'), true);
        if (!$template || !self::matches($surface['components'] ?? null, $template)) {
            return null;
        }
        $data = $surface['dataModel'] ?? null;
        if (!is_array($data) || ($data['disclosure_label'] ?? null) !== 'Sponsored'
            || !self::id_ok($data['offer_id'] ?? null) || !self::id_ok($data['placement_id'] ?? null)
            || $data['placement_id'] !== $id || (isset($placement['offer_id']) && $data['offer_id'] !== $placement['offer_id'])
            || !self::url_ok($data['tracked_url'] ?? null)) {
            return null;
        }
        foreach (array('headline', 'summary', 'cta_label') as $key) {
            if (!isset($data[$key]) || !is_string($data[$key]) || trim($data[$key]) === ''
                || strlen($data[$key]) > 4000 || !preg_match('//u', $data[$key])) {
                return null;
            }
        }
        // The receipt requires the approved copy verbatim. Never replace it with other text.
        if ($data['summary'] !== ($placement['copy'] ?? null)) {
            return null;
        }
        $verified = array_key_exists('verified_badge', $data);
        if (count($data) !== ($verified ? 8 : 7)
            || ($verified && (!is_int($data['verified_badge']) || $data['verified_badge'] < 0 || $data['verified_badge'] > 9007199254740991))) {
            return null;
        }
        return $message;
    }

    private static function text($text) {
        // WordPress processes shortcodes after rendering blocks.
        return str_replace(array('[', ']'), array('&#91;', '&#93;'), esc_html($text));
    }

    public static function render($placement, $id, $local_href, $language = 'en') {
        $message = self::validated_surface($placement, $id);
        if (!$message || !self::url_ok($local_href)) {
            return '';
        }
        $href = esc_url($local_href, array('http', 'https'));
        if ($href === '') {
            return '';
        }
        $data = $message['createSurface']['dataModel'];
        $verified = '';
        if (isset($data['verified_badge'])) {
            $count = $data['verified_badge'];
            $verified = '<span class="affilio-verified">' . esc_html(Affilio_Text::reader($count === 1 ? 'verified_one' : 'verified_many', $language, $count)) . '</span>';
        }
        $label = esc_html(Affilio_Text::reader('sponsored', $language));
        // Native mapping of the validated Card, Column, Row and fixed leaf slots.
        return '<aside role="region" aria-label="' . $label . '" class="affilio-card affilio-placement-' . esc_attr($id) . '">'
            . '<div class="affilio-column"><div class="affilio-row">'
            . '<span class="affilio-sponsored">' . $label . '</span>' . $verified . '</div>'
            . '<h3>' . self::text($data['headline']) . '</h3>'
            . '<p>' . self::text($data['summary']) . '</p><hr>'
            . '<a class="affilio-cta" href="' . $href . '" rel="sponsored nofollow noopener noreferrer">'
            . self::text($data['cta_label']) . '</a></div></aside>';
    }
}
