<?php

if (class_exists('Affilio_Patterns')) {
    return;
}

class Affilio_Patterns {
    public static function register() {
        if (!function_exists('register_block_pattern') || !function_exists('register_block_pattern_category')) {
            return;
        }
        register_block_pattern_category('allagio', array('label' => 'Allagio'));
        foreach (self::patterns() as $name => $pattern) {
            register_block_pattern('allagio/' . $name, array(
                'title' => $pattern[0],
                'categories' => array('allagio'),
                'postTypes' => array('post', 'page'),
                'content' => implode("\n\n", $pattern[1]),
            ));
        }
    }

    public static function patterns() {
        $t = array('Affilio_Text', 't');
        return array(
            'hands-on-review' => array($t('Hands-on review', 'Recensione con prova'), array(
                self::paragraph($t('[Say how you got the product, how long you used it, and whether the company gave you anything.]', '[Scrivi come hai avuto il prodotto, per quanto l\'hai usato e se l\'azienda ti ha dato qualcosa.]')),
                self::heading($t('What I tested', 'Cosa ho provato')),
                self::paragraph($t('[Describe the task, your setup, and the dates.]', '[Descrivi il compito, la configurazione e le date.]')),
                self::heading($t('What worked', 'Cosa ha funzionato')),
                self::items(array($t('[A result, with a number or a screenshot]', '[Un risultato, con un numero o una schermata]'))),
                self::heading($t('What did not work', 'Cosa non ha funzionato')),
                self::items(array($t('[A limit you ran into]', '[Un limite che hai incontrato]'))),
                self::heading($t('Who it is for, and who should skip it', 'Per chi è adatto e chi può farne a meno')),
                self::paragraph($t('[Your verdict in two sentences.]', '[Il tuo giudizio in due frasi.]')),
            )),
            'comparison' => array($t('Honest comparison', 'Confronto onesto'), array(
                self::paragraph($t('[Say which products you tested yourself and which you only read about.]', '[Scrivi quali prodotti hai provato e quali conosci solo dalle fonti.]')),
                self::table(array(
                    array('', $t('[Product A]', '[Prodotto A]'), $t('[Product B]', '[Prodotto B]')),
                    array($t('Best for', 'Ideale per'), '', ''),
                    array($t('Price, and date checked', 'Prezzo e data di verifica'), '', ''),
                    array($t('Main limit', 'Limite principale'), '', ''),
                    array($t('Tested by me', 'Provato da me'), '', ''),
                )),
                self::heading($t('Which one I would choose', 'Quale sceglierei')),
                self::paragraph($t('[Your choice, and when the other one is better.]', '[La tua scelta, e quando è meglio l\'altro.]')),
            )),
            'sponsored-tutorial' => array($t('Tutorial with one sponsor', 'Tutorial con uno sponsor'), array(
                self::paragraph($t('[Sponsor] paid for this tutorial. The steps and opinions are mine.', '[Sponsor] ha pagato questo tutorial. I passaggi e le opinioni sono miei.')),
                self::heading($t('What you will build', 'Cosa realizzerai')),
                self::paragraph($t('[The result, in one sentence.]', '[Il risultato, in una frase.]')),
                self::heading($t('Steps', 'Passaggi')),
                self::items(array($t('[Step 1]', '[Passaggio 1]'), $t('[Step 2]', '[Passaggio 2]'), $t('[Step 3]', '[Passaggio 3]')), true),
                self::heading($t('Without the sponsor', 'Senza lo sponsor')),
                self::paragraph($t('[How to do the same with another tool.]', '[Come ottenere lo stesso con un altro strumento.]')),
            )),
            'what-i-use' => array($t('What I use', 'Cosa uso'), array(
                self::paragraph($t('[Say which of these links pay you, and which products are yours.]', '[Scrivi quali di questi link ti pagano e quali prodotti sono tuoi.]')),
                self::heading($t('Every day', 'Ogni giorno')),
                self::items(array($t('[Tool]: [what you use it for, since when]', '[Strumento]: [per cosa lo usi e da quando]'))),
                self::heading($t('What I stopped using', 'Cosa non uso più')),
                self::items(array($t('[Tool]: [why]', '[Strumento]: [perché]'))),
            )),
            'work-with-me' => array($t('Work with me', 'Lavora con me'), array(
                self::paragraph($t('[Who reads this blog, and what they come for.]', '[Chi legge questo blog e cosa cerca.]')),
                self::heading($t('What we can do together', 'Cosa possiamo fare insieme')),
                self::items(array(
                    $t('A mention in an article', 'Una citazione in un articolo'),
                    $t('A sponsored tutorial', 'Un tutorial sponsorizzato'),
                    $t('An exchange of mentions', 'Uno scambio di citazioni'),
                )),
                self::heading($t('How I work', 'Come lavoro')),
                self::items(array(
                    $t('Readers always see what is paid.', 'Chi legge vede sempre cosa è a pagamento.'),
                    $t('I test a product before I review it.', 'Provo un prodotto prima di recensirlo.'),
                    $t('Opinions stay mine.', 'Le opinioni restano mie.'),
                )),
                self::paragraph($t('[How to contact you.]', '[Come contattarti.]')),
            )),
        );
    }

    private static function paragraph($text) {
        return "<!-- wp:paragraph -->\n<p>" . esc_html($text) . "</p>\n<!-- /wp:paragraph -->";
    }

    private static function heading($text) {
        return "<!-- wp:heading -->\n<h2 class=\"wp-block-heading\">" . esc_html($text) . "</h2>\n<!-- /wp:heading -->";
    }

    private static function items($rows, $ordered = false) {
        $tag = $ordered ? 'ol' : 'ul';
        $items = array_map(function ($row) {
            return "<!-- wp:list-item -->\n<li>" . esc_html($row) . "</li>\n<!-- /wp:list-item -->";
        }, $rows);
        return '<!-- wp:list ' . ($ordered ? '{"ordered":true} ' : '') . "-->\n<" . $tag . ' class="wp-block-list">' . implode("\n\n", $items) . '</' . $tag . ">\n<!-- /wp:list -->";
    }

    private static function table($rows) {
        $body = implode('', array_map(function ($row) {
            return '<tr>' . implode('', array_map(function ($cell) {
                return '<td>' . esc_html($cell) . '</td>';
            }, $row)) . '</tr>';
        }, $rows));
        return "<!-- wp:table -->\n<figure class=\"wp-block-table\"><table class=\"has-fixed-layout\"><tbody>" . $body . "</tbody></table></figure>\n<!-- /wp:table -->";
    }
}
