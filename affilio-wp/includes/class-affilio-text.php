<?php

if (class_exists('Affilio_Text')) {
    return;
}

class Affilio_Text {
    private static $reader = array(
        'affiliate' => array(
            'en' => 'Disclosure: This post may contain affiliate links, which means we may earn a commission if you click and make a purchase.',
            'it' => 'Nota: alcuni link in questa pagina sono affiliati. Se acquisti tramite questi link, posso ricevere una commissione, senza costi extra per te.',
            'es' => 'Aviso: algunos enlaces de esta página son de afiliado. Si compras a través de ellos, puedo recibir una comisión, sin coste adicional para ti.',
            'fr' => 'Note : certains liens de cette page sont des liens affiliés. Si vous achetez via ces liens, je peux recevoir une commission, sans frais supplémentaires pour vous.',
            'de' => 'Hinweis: Einige Links auf dieser Seite sind Affiliate-Links. Wenn du darüber etwas kaufst, kann ich eine Provision erhalten, ohne Mehrkosten für dich.',
            'pt' => 'Aviso: alguns links desta página são de afiliado. Se comprar através deles, posso receber uma comissão, sem custos adicionais para si.',
        ),
        'ambassador' => array(
            'en' => 'I am an ambassador for %s.',
            'it' => 'Sono ambassador di %s.',
            'es' => 'Soy embajador o embajadora de %s.',
            'fr' => 'Je suis ambassadeur ou ambassadrice de %s.',
            'de' => 'Ich bin für %s als Markenbotschaft tätig.',
            'pt' => 'Represento a marca %s como embaixador ou embaixadora.',
        ),
        'free_product' => array(
            'en' => '%s gave me a product or access for free.',
            'it' => '%s mi ha dato gratuitamente un prodotto o un accesso.',
            'es' => '%s me dio gratis un producto o un acceso.',
            'fr' => '%s m\'a offert gratuitement un produit ou un accès.',
            'de' => '%s hat mir ein Produkt oder einen Zugang kostenlos gegeben.',
            'pt' => '%s deu-me gratuitamente um produto ou um acesso.',
        ),
        'own' => array(
            'en' => '%s is my own product.',
            'it' => '%s è un mio prodotto.',
            'es' => '%s es un producto mío.',
            'fr' => '%s est mon propre produit.',
            'de' => '%s ist mein eigenes Produkt.',
            'pt' => '%s é um produto meu.',
        ),
        'sponsored' => array(
            'en' => 'Sponsored',
            'it' => 'Sponsorizzato',
            'es' => 'Patrocinado',
            'fr' => 'Sponsorisé',
            'de' => 'Anzeige',
            'pt' => 'Patrocinado',
        ),
        'verified_one' => array(
            'en' => '1 verified placement · 90 days',
            'it' => '1 inserimento verificato · 90 giorni',
            'es' => '1 inserción verificada · 90 días',
            'fr' => '1 insertion vérifiée · 90 jours',
            'de' => '1 geprüfte Platzierung · 90 Tage',
            'pt' => '1 inserção verificada · 90 dias',
        ),
        'verified_many' => array(
            'en' => '%s verified placements · 90 days',
            'it' => '%s inserimenti verificati · 90 giorni',
            'es' => '%s inserciones verificadas · 90 días',
            'fr' => '%s insertions vérifiées · 90 jours',
            'de' => '%s geprüfte Platzierungen · 90 Tage',
            'pt' => '%s inserções verificadas · 90 dias',
        ),
        'see_product' => array(
            'en' => 'See the product',
            'it' => 'Vedi il prodotto',
            'es' => 'Ver el producto',
            'fr' => 'Voir le produit',
            'de' => 'Zum Produkt',
            'pt' => 'Ver o produto',
        ),
        'sponsored_link' => array(
            'en' => 'sponsored link',
            'it' => 'link sponsorizzato',
            'es' => 'enlace patrocinado',
            'fr' => 'lien sponsorisé',
            'de' => 'Werbelink',
            'pt' => 'link patrocinado',
        ),
        'untested' => array(
            'en' => 'I have not tested the products in this article. It is based on the sources listed at the end.',
            'it' => 'Non ho provato i prodotti di questo articolo. Il testo si basa sulle fonti elencate alla fine.',
            'es' => 'No he probado los productos de este artículo. El texto se basa en las fuentes indicadas al final.',
            'fr' => 'Je n\'ai pas testé les produits de cet article. Le texte s\'appuie sur les sources indiquées à la fin.',
            'de' => 'Ich habe die Produkte in diesem Artikel nicht getestet. Der Text beruht auf den Quellen am Ende.',
            'pt' => 'Não testei os produtos deste artigo. O texto baseia-se nas fontes indicadas no final.',
        ),
        'sources' => array(
            'en' => 'Sources',
            'it' => 'Fonti',
            'es' => 'Fuentes',
            'fr' => 'Sources',
            'de' => 'Quellen',
            'pt' => 'Fontes',
        ),
        'checked' => array(
            'en' => 'checked on %s',
            'it' => 'verificata il %s',
            'es' => 'consultada el %s',
            'fr' => 'consultée le %s',
            'de' => 'geprüft am %s',
            'pt' => 'consultada em %s',
        ),
    );

    private static $common_words = array(
        'en' => 'the and of is you for with this that it are not have on your',
        'it' => 'il di che è per un una con non sono gli della più questo anche',
        'es' => 'el de que es para un una con no los las del por más este',
        'fr' => 'le de et est pour un une avec pas les des du que plus ce',
        'de' => 'der die und ist für ein eine mit nicht das den von auf mehr zu',
        'pt' => 'o de que é para um uma com não os as do da mais em',
    );

    public static function languages() {
        return array(
            'en' => 'English',
            'it' => 'Italiano',
            'es' => 'Español',
            'fr' => 'Français',
            'de' => 'Deutsch',
            'pt' => 'Português',
        );
    }

    public static function language($locale) {
        $code = strtolower(substr(trim((string) $locale), 0, 2));
        return array_key_exists($code, self::languages()) ? $code : '';
    }

    public static function detect($text) {
        $words = array_count_values(preg_split('/[^\p{L}\'’]+/u', mb_strtolower((string) $text, 'UTF-8'), -1, PREG_SPLIT_NO_EMPTY));
        $scores = array();
        foreach (self::$common_words as $language => $common) {
            $scores[$language] = array_sum(array_intersect_key($words, array_flip(explode(' ', $common))));
        }
        arsort($scores);
        $ranked = array_values($scores);
        return $ranked[0] >= 5 && $ranked[0] >= 1.5 * $ranked[1] ? (string) key($scores) : '';
    }

    public static function reader($key, $language, $value = '') {
        if (!isset(self::$reader[$key][$language])) {
            return '';
        }
        return str_replace('%s', (string) $value, self::$reader[$key][$language]);
    }

    public static function reader_all($key, $value = '') {
        return array_map(function ($text) use ($value) {
            return str_replace('%s', (string) $value, $text);
        }, self::$reader[$key]);
    }

    public static function t($en, $it) {
        $locale = function_exists('get_user_locale') ? get_user_locale() : get_locale();
        return strpos(strtolower((string) $locale), 'it') === 0 ? $it : $en;
    }
}
