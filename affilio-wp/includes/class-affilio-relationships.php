<?php

if (class_exists('Affilio_Relationships')) {
    return;
}

class Affilio_Relationships {
    const OPTION = 'affilio_relationships';
    const LIMIT = 200;

    public static function types() {
        return array('affiliate', 'ambassador', 'free_product', 'own', 'other');
    }

    public static function all() {
        $rows = get_option(self::OPTION, array());
        return is_array($rows) ? array_values($rows) : array();
    }

    public static function save($rows) {
        $clean = array();
        foreach (array_slice(is_array($rows) ? $rows : array(), 0, self::LIMIT) as $row) {
            $partner = self::sanitize($row);
            if (is_wp_error($partner)) {
                return $partner;
            }
            $clean[$partner['id']] = $partner;
        }
        $clean = array_values($clean);
        update_option(self::OPTION, $clean, false);
        return $clean;
    }

    private static function sanitize($row) {
        $row = is_array($row) ? $row : array();
        $read = function ($key) use ($row) {
            return isset($row[$key]) && is_scalar($row[$key]) ? sanitize_text_field((string) $row[$key]) : '';
        };
        $name = $read('name');
        $type = $read('type');
        $url = isset($row['url']) && is_scalar($row['url']) ? esc_url_raw(trim((string) $row['url'])) : '';
        $domain = self::host(strpos($read('domain'), '//') === false ? 'https://' . $read('domain') : $read('domain'));
        if ($domain === '' && $type !== 'affiliate') {
            $domain = self::host($url);
        }
        if (mb_strlen($name, 'UTF-8') < 2 || !in_array($type, self::types(), true)) {
            return new WP_Error('affilio_partner', Affilio_Text::t('Each partner needs a name and a type.', 'Ogni partner deve avere un nome e un tipo.'), array('status' => 400));
        }
        if ($url !== '' && strpos($url, 'https://') !== 0) {
            return new WP_Error('affilio_partner', Affilio_Text::t('The link must start with https://.', 'Il link deve iniziare con https://.'), array('status' => 400));
        }
        if ($type === 'other' && $read('note') === '') {
            return new WP_Error('affilio_partner', Affilio_Text::t('Describe this relationship. Readers will see the text.', 'Descrivi questo rapporto. I lettori vedranno il testo.'), array('status' => 400));
        }
        $id = $read('id');
        if (!preg_match('/^[a-z0-9]{8,32}$/', $id)) {
            $id = substr(md5($name . '|' . $url . '|' . wp_generate_uuid4()), 0, 12);
        }
        return array(
            'id' => $id,
            'name' => $name,
            'domain' => $domain,
            'type' => $type,
            'url' => $url,
            'note' => $read('note'),
        );
    }

    public static function host($url) {
        $host = wp_parse_url(trim((string) $url), PHP_URL_HOST);
        if (!is_string($host) || strpos($host, '.') === false) {
            return '';
        }
        return preg_replace('/^www\./', '', strtolower($host));
    }

    public static function on_domain($host, $domain) {
        if ($host === '' || $domain === '') {
            return false;
        }
        return $host === $domain || substr($host, -strlen('.' . $domain)) === '.' . $domain;
    }

    public static function is_paid($partner) {
        return $partner['type'] !== 'own';
    }
}
