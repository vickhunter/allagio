<?php

if (class_exists('Affilio_Audit')) {
    return;
}

class Affilio_Audit {
    const STALE_DAYS = 90;
    const PRICES_CHECKED_META = '_affilio_prices_checked';
    const IGNORED_META = '_affilio_ignored';

    private static $network_hosts = array(
        'amzn.to', 'amzn.eu', 'awin1.com', 'shareasale.com', 'shareasale-analytics.com', 'sjv.io', 'pxf.io',
        'anrdoezrs.net', 'dpbolvw.net', 'jdoqocy.com', 'kqzyfj.com', 'tkqlhce.com', 'emjcd.com', 'prf.hn',
        'linksynergy.com', 'tradedoubler.com', 'go.skimresources.com', 'viglink.com', 'partnerize.com',
        'webgains.com', 'effiliation.com', 'financeads.net', 'digistore24.com', 'hop.clickbank.net', 'ebay.us',
    );
    private static $tracking_params = array(
        'aff', 'affid', 'aff_id', 'affiliate', 'affiliate_id', 'affiliateid', 'ref', 'refid', 'referral',
        'referralcode', 'mktafcode', 'via', 'partner', 'partner_id', 'irclickid', 'awc', 'fpr',
    );
    private static $untracked_hosts = array(
        'twitter.com', 'x.com', 'facebook.com', 'linkedin.com', 'pinterest.com', 'reddit.com', 'threads.net', 'bsky.app',
        't.me', 'wa.me', 'whatsapp.com', 'telegram.me', 'github.com', 'gitlab.com', 'githubusercontent.com', 'wikipedia.org',
        'youtube.com', 'youtu.be', 'google.com', 'news.ycombinator.com',
    );
    private static $unlinkable = array('a', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'code', 'pre', 'script', 'style', 'button', 'textarea', 'select', 'figcaption', 'svg');
    private static $void_tags = array('area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input', 'link', 'meta', 'source', 'track', 'wbr');

    public static function findings($post) {
        $content = (string) $post->post_content;
        $partners = Affilio_Relationships::all();
        $language = Affilio_Text::detect(self::plain_text($content)) ?: Affilio_Text::language(Affilio_Inserter::content_locale($post));
        $links = self::links($content);
        $found = array_filter(array(
            self::unmarked_links($content, $links, $partners),
            self::missing_disclosure($content, $links, $partners, $language),
            self::old_prices($post),
        ));
        foreach ($partners as $partner) {
            $mention = self::unlinked_mention($content, $links, $partner, $language);
            if ($mention) {
                $found[] = $mention;
            }
        }
        $ignored = get_post_meta($post->ID, self::IGNORED_META, true);
        $ignored = is_array($ignored) ? $ignored : array();
        return array_values(array_filter($found, function ($finding) use ($ignored) {
            return !in_array($finding['key'], $ignored, true);
        }));
    }

    public static function finding($post, $key) {
        foreach (self::findings($post) as $finding) {
            if ($finding['key'] === $key) {
                return $finding;
            }
        }
        return null;
    }

    private static function key($type, $parts) {
        return $type . ':' . substr(md5(implode('|', $parts)), 0, 8);
    }

    private static function unmarked_links($content, $links, $partners) {
        $edits = array();
        foreach ($links as $link) {
            if (!self::is_paid_link($link, $partners) || in_array('sponsored', $link['rel'], true)) {
                continue;
            }
            $edits[] = array(
                'start' => $link['start'],
                'old' => $link['tag'],
                'new' => self::with_rel($link['tag'], array_merge($link['rel'], array('sponsored', 'nofollow'))),
            );
        }
        if (!$edits) {
            return null;
        }
        $count = count($edits);
        return array(
            'key' => self::key('mark_sponsored', array_column($edits, 'old')),
            'type' => 'mark_sponsored',
            'title' => $count === 1
                ? Affilio_Text::t('1 paid link is not marked as sponsored', '1 link a pagamento non è segnalato come sponsorizzato')
                : sprintf(Affilio_Text::t('%d paid links are not marked as sponsored', '%d link a pagamento non sono segnalati come sponsorizzati'), $count),
            'detail' => Affilio_Text::t('Search engines ask for this mark. Readers see no difference.', 'I motori di ricerca chiedono questo segnale. Per chi legge non cambia nulla.'),
            'edits' => $edits,
        );
    }

    private static function missing_disclosure($content, $links, $partners, $language) {
        $needed = self::undisclosed($content, $links, $partners);
        if (!$needed) {
            return null;
        }
        $edit = self::disclosure_edit($content, $needed, $language);
        return array(
            'key' => self::key('add_disclosure', array_merge(array_column($needed, 'key'), array_column($needed, 'name'))),
            'type' => 'add_disclosure',
            'title' => Affilio_Text::t('Readers are not told about a paid relationship', 'Chi legge non viene avvisato di un rapporto commerciale'),
            'detail' => $edit
                ? Affilio_Text::t('Adds one sentence at the top of the post.', 'Aggiunge una frase all\'inizio dell\'articolo.')
                : Affilio_Text::t('Allagio has no sentence for the language of this post. Please add your own.', 'Allagio non ha una frase nella lingua di questo articolo. Aggiungi la tua.'),
            'edits' => $edit ? array($edit) : array(),
        );
    }

    private static function old_prices($post) {
        $prices = self::prices(self::plain_text($post->post_content));
        if (!$prices || self::prices_checked_at($post) > time() - self::STALE_DAYS * 86400) {
            return null;
        }
        return array(
            'key' => self::key('stale_prices', $prices),
            'type' => 'stale_prices',
            'title' => sprintf(Affilio_Text::t('Prices last checked on %s', 'Prezzi verificati l\'ultima volta il %s'), gmdate('Y-m-d', self::prices_checked_at($post))),
            'detail' => sprintf(Affilio_Text::t('Check these, then confirm: %s', 'Controllali, poi conferma: %s'), implode(', ', array_slice($prices, 0, 6))),
            'edits' => array(),
        );
    }

    private static function unlinked_mention($content, $links, $partner, $language) {
        if ($partner['url'] === '') {
            return null;
        }
        $target = Affilio_Relationships::host($partner['url']);
        foreach ($links as $link) {
            $host = Affilio_Relationships::host($link['href']);
            if (Affilio_Relationships::on_domain($host, $partner['domain']) || ($host !== '' && $host === $target)) {
                return null;
            }
        }
        $mention = self::first_mention($content, $partner['name']);
        if (!$mention) {
            return null;
        }
        $rel = Affilio_Relationships::is_paid($partner) ? ' rel="sponsored nofollow"' : '';
        $anchor = '<a href="' . esc_url($partner['url']) . '"' . $rel . '>' . $mention['text'] . '</a>';
        $edits = array(array('start' => $mention['start'], 'old' => $mention['text'], 'new' => $anchor));
        $after = substr_replace($content, $anchor, $mention['start'], strlen($mention['text']));
        $needed = self::undisclosed($after, self::links($after), array($partner));
        if ($needed) {
            $disclosure = self::disclosure_edit($content, $needed, $language);
            if (!$disclosure) {
                return null;
            }
            array_unshift($edits, $disclosure);
        }
        return array(
            'key' => self::key('link_mention', array($partner['id'])),
            'type' => 'link_mention',
            'title' => sprintf(Affilio_Text::t('%s is mentioned without your link', '%s è citato senza il tuo link'), $partner['name']),
            'detail' => $needed
                ? Affilio_Text::t('Links the first mention and tells readers about it.', 'Collega la prima citazione e lo dice a chi legge.')
                : Affilio_Text::t('Links the first mention.', 'Collega la prima citazione.'),
            'edits' => $edits,
        );
    }

    private static function undisclosed($content, $links, $partners) {
        $text = self::plain_text($content);
        $needed = array();
        $affiliate = false;
        foreach ($links as $link) {
            $affiliate = $affiliate || self::is_affiliate_link($link, $partners);
        }
        if ($affiliate && !self::discloses_affiliation($text)) {
            $needed[] = array('key' => 'affiliate', 'name' => '', 'note' => '');
        }
        foreach ($partners as $partner) {
            if ($partner['type'] === 'affiliate' || !self::mentions($text, $links, $partner) || self::discloses_partner($text, $partner)) {
                continue;
            }
            $needed[] = array('key' => $partner['type'], 'name' => $partner['name'], 'note' => $partner['note']);
        }
        return $needed;
    }

    private static function disclosure_edit($content, $needed, $language) {
        $sentences = array();
        foreach ($needed as $item) {
            $sentence = $item['key'] === 'other' ? $item['note'] : Affilio_Text::reader($item['key'], $language, $item['name']);
            if ($sentence === '') {
                return null;
            }
            $sentences[] = $sentence;
        }
        $html = '<p class="allagio-disclosure">' . esc_html(implode(' ', $sentences)) . '</p>';
        if (strpos($content, '<!-- wp:') !== false) {
            $html = '<!-- wp:paragraph {"className":"allagio-disclosure"} -->' . "\n" . $html . "\n<!-- /wp:paragraph -->";
        }
        return array('start' => 0, 'old' => '', 'new' => $html . "\n\n");
    }

    public static function discloses_affiliation($text) {
        $pattern = '/affiliate (?:links?|disclosure|partner|programme?)|(?:links?|enlaces?|liens?)[^.]{0,40}(?:affiliat|afiliad|affili[ée])|affiliat[^.]{0,40}links?'
            . '|(?:earn|receiv|get|ricev|guadagn|percep|otteng|recib|reçoi|recevoir|erhalt|receb)\w*[^.]{0,60}(?:commission|comisi|provision|comiss)'
            . '|commission[^.]{0,80}(?:acquist|purchase|link|achat)|amazon associate|affiliato amazon'
            . '|sponsored (?:post|link|content|article)|(?:post|link|contenut[oi]|articolo) sponsorizzat|paid partnership|collaborazione (?:a pagamento|retribuita)|#(?:ad|adv|sponsored)\b/iu';
        return (bool) preg_match($pattern, $text);
    }

    private static function discloses_partner($text, $partner) {
        if ($partner['type'] === 'other') {
            return stripos($text, $partner['note']) !== false;
        }
        foreach (Affilio_Text::reader_all($partner['type'], $partner['name']) as $sentence) {
            if (stripos($text, $sentence) !== false) {
                return true;
            }
        }
        $words = array(
            'ambassador' => 'ambassador|ambasciat|embajador|ambassadeur|ambassadrice|testimonial|collaboro|i work with|paid partner',
            'free_product' => 'mi (?:ha|hanno) (?:dato|regalat|fornit|inviat|offert)|ricevut[oa][^.]{0,40}(?:gratis|gratuit|omaggio)|gifted|(?:gave|sent|provided) (?:me|us)|received[^.]{0,40}free',
            'own' => '\bmy (?:own )?(?:product|app|tool|company|startup|project)|\bmio (?:prodotto|progetto)|\bmia (?:app|azienda)|\bi (?:built|made|created|founded)|\bho (?:creato|fondato|sviluppato|costruito)',
        );
        $name = preg_quote($partner['name'], '/');
        $near = '(?:' . $words[$partner['type']] . ')';
        return (bool) preg_match('/' . $near . '.{0,160}' . $name . '|' . $name . '.{0,160}' . $near . '/isu', $text);
    }

    private static function mentions($text, $links, $partner) {
        foreach ($links as $link) {
            if (Affilio_Relationships::on_domain(Affilio_Relationships::host($link['href']), $partner['domain'])) {
                return true;
            }
        }
        return (bool) preg_match(self::name_pattern($partner['name']), $text);
    }

    private static function is_paid_link($link, $partners) {
        if (self::is_affiliate_link($link, $partners)) {
            return true;
        }
        $host = Affilio_Relationships::host($link['href']);
        foreach ($partners as $partner) {
            if ($partner['type'] !== 'affiliate' && Affilio_Relationships::is_paid($partner) && Affilio_Relationships::on_domain($host, $partner['domain'])) {
                return true;
            }
        }
        return false;
    }

    public static function is_affiliate_link($link, $partners) {
        $href = $link['href'];
        $host = Affilio_Relationships::host($href);
        $path = (string) wp_parse_url($href, PHP_URL_PATH);
        if ($host === '' || $host === Affilio_Relationships::host(home_url('/'))) {
            $base = rtrim((string) wp_parse_url(home_url('/'), PHP_URL_PATH), '/');
            if ($base !== '' && strpos($path, $base . '/') === 0) {
                $path = substr($path, strlen($base));
            }
            return (bool) preg_match('#^/(?:v1/)?(?:go|recommends|refer)/[^/]+#', $path);
        }
        if (preg_match('#/v1/go/[^/]+#', $path)) {
            return true;
        }
        foreach (self::$network_hosts as $network) {
            if (Affilio_Relationships::on_domain($host, $network)) {
                return true;
            }
        }
        $query = array();
        parse_str((string) wp_parse_url($href, PHP_URL_QUERY), $query);
        $query = array_change_key_case($query, CASE_LOWER);
        if (isset($query['tag']) && preg_match('/(?:^|\.)amazon\.[a-z.]+$/', $host)) {
            return true;
        }
        $untracked = array_filter(self::$untracked_hosts, function ($known) use ($host) {
            return Affilio_Relationships::on_domain($host, $known);
        });
        if (!$untracked && array_intersect(array_keys($query), self::$tracking_params)) {
            return true;
        }
        foreach ($partners as $partner) {
            if ($partner['type'] === 'affiliate' && self::same_address($href, $partner['url'])) {
                return true;
            }
        }
        return false;
    }

    private static function same_address($left, $right) {
        $normalize = function ($url) {
            return rtrim(preg_replace('#^https?://(?:www\.)?#i', '', trim((string) $url)), '/');
        };
        return $normalize($right) !== '' && $normalize($left) === $normalize($right);
    }

    public static function prices($text) {
        preg_match_all('/(?:[€$£]\s?\d[\d.,]*|\d[\d.,]*\s?(?:€|£|\$|EUR\b|USD\b|GBP\b|euro\b|dollar[si]\b))/iu', $text, $matches);
        return array_values(array_unique(array_map(function ($price) {
            return rtrim(trim($price), '.,');
        }, $matches[0])));
    }

    public static function prices_checked_at($post) {
        $checked = (string) get_post_meta($post->ID, self::PRICES_CHECKED_META, true);
        $modified = isset($post->post_modified_gmt) ? (string) $post->post_modified_gmt : '';
        $time = strtotime(($checked !== '' ? $checked : $modified) . ' UTC');
        return $time > 0 ? $time : time();
    }

    public static function plain_text($html) {
        $html = preg_replace('#<(script|style)\b[^>]*>.*?</\1>#is', ' ', (string) $html);
        $html = preg_replace(array('/<!--.*?-->/s', '#</?(?:p|li|ul|ol|h[1-6]|div|td|tr|table|blockquote|figure|br)\b[^>]*>#i'), ' ', (string) $html);
        $text = html_entity_decode(wp_strip_all_tags((string) $html), ENT_QUOTES | ENT_HTML5, 'UTF-8');
        return trim((string) preg_replace('/\s+/u', ' ', $text));
    }

    private static function name_pattern($name) {
        return '/(?<![\p{L}\p{N}_@.\/-])' . preg_quote($name, '/') . '(?![\p{L}\p{N}_-]|\.\p{L})/iu';
    }

    private static function first_mention($content, $name) {
        $pattern = self::name_pattern(esc_html($name));
        foreach (self::text_runs(self::without_placements($content)) as $run) {
            preg_match_all($pattern, $run['text'], $matches, PREG_OFFSET_CAPTURE);
            foreach ($matches[0] as $match) {
                $before = substr($run['text'], 0, $match[1]);
                if (strrpos($before, '[') <= strrpos($before, ']')) {
                    return array('start' => $run['start'] + $match[1], 'text' => $match[0]);
                }
            }
        }
        return null;
    }

    private static function without_placements($content) {
        return (string) preg_replace_callback('#<(aside|p)\b[^>]*\baffilio-(?:placement|disclosure)-[^>]*>.*?</\1>#is', function ($match) {
            return str_repeat(' ', strlen($match[0]));
        }, $content);
    }

    private static function tags($content) {
        preg_match_all('/<!--.*?-->|<\/?[a-zA-Z](?:"[^"]*"|\'[^\']*\'|[^\'">])*+>/s', $content, $matches, PREG_OFFSET_CAPTURE);
        $tags = array();
        foreach ($matches[0] as $match) {
            preg_match('/^<(\/?)([a-zA-Z][a-zA-Z0-9-]*)/', $match[0], $parts);
            $tags[] = array(
                'start' => $match[1],
                'raw' => $match[0],
                'name' => isset($parts[2]) ? strtolower($parts[2]) : '',
                'closing' => isset($parts[1]) && $parts[1] === '/',
            );
        }
        return $tags;
    }

    private static function text_runs($content) {
        $runs = array();
        $open = array();
        $cursor = 0;
        foreach (self::tags($content) as $tag) {
            if ($tag['start'] > $cursor && !array_intersect($open, self::$unlinkable)) {
                $runs[] = array('start' => $cursor, 'text' => substr($content, $cursor, $tag['start'] - $cursor));
            }
            $cursor = $tag['start'] + strlen($tag['raw']);
            if ($tag['name'] === '' || in_array($tag['name'], self::$void_tags, true) || substr($tag['raw'], -2) === '/>') {
                continue;
            }
            if (!$tag['closing']) {
                $open[] = $tag['name'];
                continue;
            }
            $match = array_search($tag['name'], array_reverse($open, true), true);
            if ($match !== false) {
                $open = array_slice($open, 0, $match);
            }
        }
        if ($cursor < strlen($content) && !array_intersect($open, self::$unlinkable)) {
            $runs[] = array('start' => $cursor, 'text' => substr($content, $cursor));
        }
        return $runs;
    }

    public static function links($content) {
        $links = array();
        foreach (self::tags((string) $content) as $tag) {
            if ($tag['name'] !== 'a' || $tag['closing']) {
                continue;
            }
            $href = self::attribute($tag['raw'], 'href');
            if (!$href) {
                continue;
            }
            $rel = self::attribute($tag['raw'], 'rel');
            $links[] = array(
                'start' => $tag['start'],
                'tag' => $tag['raw'],
                'href' => html_entity_decode($href['value'], ENT_QUOTES | ENT_HTML5, 'UTF-8'),
                'rel' => $rel ? array_values(array_filter(preg_split('/\s+/', strtolower($rel['value'])))) : array(),
            );
        }
        return $links;
    }

    private static function attribute($tag, $wanted) {
        preg_match_all('/\s([^\s=>"\'\/]+)(?:\s*=\s*("[^"]*"|\'[^\']*\'|[^\s"\'>]+))?/', $tag, $matches, PREG_SET_ORDER | PREG_OFFSET_CAPTURE);
        foreach ($matches as $match) {
            if (strtolower($match[1][0]) === $wanted) {
                return array(
                    'start' => $match[0][1],
                    'raw' => $match[0][0],
                    'value' => isset($match[2]) ? trim($match[2][0], '"\'') : '',
                );
            }
        }
        return null;
    }

    private static function with_rel($tag, $tokens) {
        $value = ' rel="' . esc_attr(implode(' ', array_unique($tokens))) . '"';
        $rel = self::attribute($tag, 'rel');
        if ($rel) {
            return substr_replace($tag, $value, $rel['start'], strlen($rel['raw']));
        }
        return preg_replace('/\s*\/?>$/', $value . '>', $tag);
    }
}
