<?php

if (class_exists('Affilio_Listing')) {
    return;
}

class Affilio_Listing {
    const ACTION = 'affilio_listing';
    const APPROVAL_OPTION = 'affilio_listing_approval_url';
    const KIND = 'web.article';

    private $api;

    public function __construct($api) {
        $this->api = $api;
    }

    public static function audiences() {
        return array(
            '' => Affilio_Text::t('I prefer not to say', 'Preferisco non dirlo'),
            '<1k' => Affilio_Text::t('Fewer than 1,000', 'Meno di 1.000'),
            '1k-10k' => Affilio_Text::t('1,000 to 10,000', 'Da 1.000 a 10.000'),
            '10k-100k' => Affilio_Text::t('10,000 to 100,000', 'Da 10.000 a 100.000'),
            '100k-1m' => Affilio_Text::t('100,000 to 1 million', 'Da 100.000 a 1 milione'),
            '>1m' => Affilio_Text::t('More than 1 million', 'Più di 1 milione'),
        );
    }

    public function handle() {
        if (!current_user_can('manage_options')) {
            wp_die(esc_html(Affilio_Text::t('Administrator access required.', 'Serve un amministratore.')), '', array('response' => 403));
        }
        check_admin_referer(self::ACTION);
        $this->apply(wp_unslash($_POST));
        wp_safe_redirect(admin_url('admin.php?page=affilio-settings#affilio-listing'));
        exit;
    }

    public function apply($input) {
        $input = is_array($input) ? $input : array();
        $id = $this->text($input, 'space');
        $path = '/spaces' . ($id === '' ? '' : '/' . rawurlencode($id));
        if ($this->text($input, 'step') === 'withdraw' && $id !== '') {
            $response = $this->api->request('POST', $path . '/withdraw', array());
            if (!$this->succeeded($response)) {
                $this->remember('error', $this->problem($response));
                return;
            }
            delete_option(self::APPROVAL_OPTION);
            $this->remember('success', Affilio_Text::t('Your blog is no longer listed.', 'Il tuo blog non è più nell\'elenco.'));
            return;
        }
        $this->prove_address();
        if ($this->text($input, 'step') === 'prove' && $id !== '') {
            $response = $this->api->request('POST', $path . '/verify', array());
            if (!$this->succeeded($response)) {
                $this->remember('error', $this->problem($response));
                return;
            }
            if (!empty($response['data']['space']['verified'])) {
                $this->remember('success', Affilio_Text::t('Your address is confirmed.', 'Il tuo indirizzo è confermato.'));
                return;
            }
            $this->remember('error', Affilio_Text::t('Allagio could not confirm the address. Check that your site is public and that no cache or security plugin blocks it, then try again.', 'Allagio non ha potuto confermare l\'indirizzo. Controlla che il sito sia pubblico e che nessun plugin di cache o sicurezza lo blocchi, poi riprova.'));
            return;
        }
        $fields = $this->fields($input);
        $response = $id === ''
            ? $this->api->request('POST', $path, $fields + array('kind' => self::KIND, 'url' => home_url('/')))
            : $this->api->request('PATCH', $path, $fields);
        if (!$this->succeeded($response)) {
            $this->remember('error', $this->problem($response), $fields);
            return;
        }
        $data = $response['data'];
        if (isset($data['space']['status']) && $data['space']['status'] === 'listed') {
            delete_option(self::APPROVAL_OPTION);
            $this->remember('success', Affilio_Text::t('Your blog is listed.', 'Il tuo blog è nell\'elenco.'));
            return;
        }
        $url = isset($data['waiting']['url']) && is_string($data['waiting']['url']) ? $data['waiting']['url'] : '';
        if (strpos($url, $this->origin() . '/') === 0) {
            update_option(self::APPROVAL_OPTION, $url, false);
        }
        $this->remember('success', Affilio_Text::t('Sent. It is listed once you say yes in Allagio.', 'Inviato. Entra nell\'elenco quando dici di sì in Allagio.'));
    }

    public function render() {
        $response = $this->api->request('GET', '/spaces');
        $code = is_wp_error($response) ? 0 : (int) $response['code'];
        if ($code === 404) {
            return;
        }
        echo '<div id="affilio-listing" class="affilio-panel"><h2>' . esc_html(Affilio_Text::t('Let sponsors find this blog', 'Fatti trovare dagli sponsor')) . '</h2>';
        $notice = $this->take_notice();
        if ($notice) {
            echo '<div class="notice notice-' . esc_attr($notice['type']) . ' inline" role="status"><p>' . esc_html($notice['text']) . '</p></div>';
        }
        if ($code === 409) {
            $this->render_account_first();
        } elseif ($code !== 200) {
            echo '<p>' . esc_html(Affilio_Text::t('Allagio did not answer, so the listing cannot be shown. Try again shortly.', 'Allagio non ha risposto, quindi l\'elenco non si può mostrare. Riprova tra poco.')) . '</p>';
        } else {
            $spaces = isset($response['data']['spaces']) && is_array($response['data']['spaces']) ? $response['data']['spaces'] : array();
            $this->render_listing(self::own_space($spaces), $notice ? $notice['fields'] : array());
        }
        echo '</div>';
    }

    private function prove_address() {
        $site = $this->api->refresh_verification_token();
        if (isset($site['site_id']) && empty($site['verified'])) {
            $this->api->request('POST', '/sites/' . rawurlencode($site['site_id']) . '/verify', array());
        }
    }

    public static function own_space($spaces) {
        $own = array();
        foreach ($spaces as $space) {
            if (!is_array($space) || !isset($space['id'], $space['kind'], $space['url']) || $space['kind'] !== self::KIND || untrailingslashit($space['url']) !== untrailingslashit(home_url())) {
                continue;
            }
            if (self::status($space) !== 'withdrawn') {
                return $space;
            }
            $own = $space;
        }
        return $own;
    }

    private static function status($space) {
        return isset($space['status']) ? $space['status'] : '';
    }

    private function render_account_first() {
        echo '<p>' . esc_html(Affilio_Text::t('Connect your Allagio account first. Then you can choose to list this blog, so that sponsors can find it.', 'Collega prima il tuo account Allagio. Poi puoi scegliere di mettere questo blog nell\'elenco, così gli sponsor lo trovano.')) . '</p>';
        echo '<p><a class="button" href="' . esc_url(admin_url('admin.php?page=affilio-distribution')) . '">' . esc_html(Affilio_Text::t('Connect your account', 'Collega il tuo account')) . '</a></p>';
    }

    private function render_listing($space, $typed) {
        $status = self::status($space);
        if ($status === 'listed') {
            echo '<p><strong>' . esc_html(Affilio_Text::t('Your blog is listed. Sponsors can find it.', 'Il tuo blog è nell\'elenco. Gli sponsor lo trovano.')) . '</strong></p>';
        } elseif ($status === 'waiting') {
            $url = (string) get_option(self::APPROVAL_OPTION, '');
            echo '<p><strong>' . esc_html(Affilio_Text::t('Your blog is not listed yet. It waits for your yes in Allagio.', 'Il tuo blog non è ancora nell\'elenco. Aspetta il tuo sì in Allagio.')) . '</strong></p>';
            echo '<p><a class="button button-primary" target="_blank" rel="noopener" href="' . esc_url($url !== '' ? $url : $this->origin() . '/owner/deals') . '">' . esc_html(Affilio_Text::t('Open Allagio to decide', 'Apri Allagio per decidere')) . '</a></p>';
        } else {
            echo '<p>' . esc_html(Affilio_Text::t('This blog is not listed. If you list it, sponsors can find it and send you proposals. You decide on each one.', 'Questo blog non è nell\'elenco. Se lo aggiungi, gli sponsor possono trovarlo e mandarti proposte. Decidi tu su ognuna.')) . '</p>';
        }
        $live = $status === 'listed' || $status === 'waiting';
        if ($live && empty($space['verified'])) {
            $this->open_form($space['id'], 'prove');
            echo '<p>' . esc_html(Affilio_Text::t('Sponsors see that the address is not confirmed yet.', 'Gli sponsor vedono che l\'indirizzo non è ancora confermato.')) . '</p>';
            echo '<p><button type="submit" class="button">' . esc_html(Affilio_Text::t('Confirm the address', 'Conferma l\'indirizzo')) . '</button></p></form>';
        }
        if ($live) {
            echo '<details' . ($typed ? ' open' : '') . '><summary>' . esc_html(Affilio_Text::t('Change what is shown', 'Cambia ciò che si vede')) . '</summary>';
        }
        $this->render_form($space, $typed, $live);
        if ($live) {
            echo '</details>';
            $this->open_form(isset($space['id']) ? $space['id'] : '', 'withdraw');
            echo '<p><button type="submit" class="button">' . esc_html(Affilio_Text::t('Take it down', 'Togli dall\'elenco')) . '</button></p></form>';
            echo '<p class="description">' . esc_html(Affilio_Text::t('Turning off or deleting the plugin does not take your blog off the list. Take it down here, or in Allagio.', 'Se disattivi o elimini il plugin, il blog resta nell\'elenco. Toglilo da qui oppure da Allagio.')) . '</p>';
        }
    }

    private function render_form($space, $typed, $live) {
        $shown = $typed + $space + array('title' => get_bloginfo('name'), 'topics' => array(), 'languages' => array(self::site_language()), 'audience' => '');
        $this->open_form(isset($space['id']) ? $space['id'] : '', 'save');
        echo '<p>' . esc_html(Affilio_Text::t('Anyone looking for a place for a mention sees:', 'Chi cerca uno spazio per una menzione vede:')) . '</p><table class="form-table">';
        $this->text_row('title', Affilio_Text::t('Name', 'Nome'), $shown['title'], '', 'required maxlength="120"');
        $this->text_row('topics', Affilio_Text::t('Subjects', 'Argomenti'), implode(', ', $shown['topics']), Affilio_Text::t('Up to 5, separated by commas. For example: travel, photography.', 'Fino a 5, separati da virgole. Per esempio: viaggi, fotografia.'));
        $this->text_row('languages', Affilio_Text::t('Language', 'Lingua'), implode(', ', $shown['languages']), Affilio_Text::t('A code such as en or it.', 'Un codice come it o en.'));
        echo '<tr><th><label for="affilio-listing-audience">' . esc_html(Affilio_Text::t('People you reach', 'Persone che raggiungi')) . '</label></th><td><select id="affilio-listing-audience" name="audience">';
        foreach (self::audiences() as $size => $label) {
            echo '<option value="' . esc_attr($size) . '"' . ($size === $shown['audience'] ? ' selected' : '') . '>' . esc_html($label) . '</option>';
        }
        echo '</select><p class="description">' . esc_html(Affilio_Text::t('Only a range, marked as your own count.', 'Solo una fascia, indicata come stima tua.')) . '</p></td></tr></table>';
        echo '<p>' . esc_html(sprintf(Affilio_Text::t('Only a partner in an active deal also sees the address: %s', 'Solo un partner con un accordo attivo vede anche l\'indirizzo: %s'), home_url('/'))) . '</p>';
        echo '<p>' . esc_html(Affilio_Text::t('Nothing is sent until you press the button. You may then be asked for a final yes in Allagio.', 'Non viene inviato nulla finché non premi il pulsante. Poi Allagio può chiederti un ultimo sì.')) . '</p>';
        if (self::status($space) === 'listed') {
            echo '<p>' . esc_html(Affilio_Text::t('After a change, the blog may leave the list until you say yes again.', 'Dopo una modifica, il blog può uscire dall\'elenco finché non dici di nuovo di sì.')) . '</p>';
        }
        echo '<p><button type="submit" class="button button-primary">' . esc_html($live ? Affilio_Text::t('Send the change', 'Invia la modifica') : Affilio_Text::t('List this blog', 'Metti il blog nell\'elenco')) . '</button></p></form>';
    }

    private function open_form($id, $step) {
        echo '<form method="post" action="' . esc_url(admin_url('admin-post.php')) . '">';
        wp_nonce_field(self::ACTION);
        foreach (array('action' => self::ACTION, 'step' => $step, 'space' => $id) as $name => $value) {
            echo '<input type="hidden" name="' . esc_attr($name) . '" value="' . esc_attr($value) . '" />';
        }
    }

    private function text_row($name, $label, $value, $help = '', $attributes = '') {
        echo '<tr><th><label for="affilio-listing-' . esc_attr($name) . '">' . esc_html($label) . '</label></th><td>';
        echo '<input type="text" class="regular-text" id="affilio-listing-' . esc_attr($name) . '" name="' . esc_attr($name) . '" value="' . esc_attr($value) . '" ' . $attributes . ' />';
        echo ($help === '' ? '' : '<p class="description">' . esc_html($help) . '</p>') . '</td></tr>';
    }

    private function fields($input) {
        $audience = $this->raw($input, 'audience');
        return array(
            'title' => $this->text($input, 'title'),
            'topics' => array_map('sanitize_title', $this->items($input, 'topics')),
            'languages' => $this->items($input, 'languages'),
            'audience' => array_key_exists($audience, self::audiences()) ? $audience : '',
        );
    }

    private function raw($input, $name) {
        return isset($input[$name]) && is_string($input[$name]) ? $input[$name] : '';
    }

    private function text($input, $name) {
        return sanitize_text_field($this->raw($input, $name));
    }

    private function items($input, $name) {
        return array_values(array_filter(array_map('trim', explode(',', $this->text($input, $name))), 'strlen'));
    }

    private function succeeded($response) {
        return !is_wp_error($response) && $response['code'] >= 200 && $response['code'] < 300;
    }

    private function problem($response) {
        $body = !is_wp_error($response) && isset($response['data']['body']) && is_array($response['data']['body']) ? $response['data']['body'] : array();
        $known = array(
            '/title' => Affilio_Text::t('Write a name of at most 120 characters, without contact details or web addresses.', 'Scrivi un nome di massimo 120 caratteri, senza contatti né indirizzi web.'),
            '/topics' => Affilio_Text::t('Write up to 5 short subjects, separated by commas.', 'Scrivi fino a 5 argomenti brevi, separati da virgole.'),
            '/languages' => Affilio_Text::t('Write the language as a code, such as en or it.', 'Scrivi la lingua come codice, per esempio it o en.'),
        );
        $field = isset($body['field']) && is_string($body['field']) ? $body['field'] : '';
        if (isset($known[$field])) {
            return $known[$field];
        }
        if (isset($body['message']) && is_string($body['message']) && $body['message'] !== '') {
            return $body['message'];
        }
        return Affilio_Text::t('Allagio did not accept the request. Nothing changed. Try again shortly.', 'Allagio non ha accettato la richiesta. Non è cambiato nulla. Riprova tra poco.');
    }

    private function origin() {
        return preg_replace('#/v1/?$#', '', Affilio_API::resolve_base_url());
    }

    private static function site_language() {
        return strtolower(strtok(get_locale(), '_'));
    }

    private function notice_key() {
        return 'affilio_listing_notice_' . (int) wp_get_current_user()->ID;
    }

    private function remember($type, $text, $fields = array()) {
        set_transient($this->notice_key(), array('type' => $type, 'text' => $text, 'fields' => $fields), 120);
    }

    private function take_notice() {
        $notice = get_transient($this->notice_key());
        delete_transient($this->notice_key());
        return is_array($notice) ? $notice : null;
    }
}
