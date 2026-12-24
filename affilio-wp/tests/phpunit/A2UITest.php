<?php

use PHPUnit\Framework\TestCase;

if (!class_exists(TestCase::class)) {
    return;
}

require_once dirname(__DIR__) . '/fixtures/sponsored.php';

/** @runTestsInSeparateProcesses */
class A2UITest extends TestCase {
    protected function setUp(): void {
        require_once dirname(__DIR__) . '/d033-harness.php';
        require_once dirname(__DIR__, 2) . '/includes/class-affilio-plugin-ack.php';
        require_once dirname(__DIR__, 2) . '/includes/class-affilio-distribution.php';
        $GLOBALS['options']['affilio_plugin_key'] = 'test-only';
    }

    private function publish($placement) {
        $post = (object) array('ID' => 7, 'post_type' => 'post', 'post_status' => 'publish',
            'post_title' => 'Post', 'post_content' => '<p>Article.</p>');
        $GLOBALS['post'] = $post;
        $GLOBALS['posts'] = array($post);
        $api = new class {
            public $placement;
            public $receipt;
            public function request($method, $path, $body = null) {
                if (strpos($path, '/receipt') !== false) {
                    $this->receipt = $body['published_text'];
                }
                return array('code' => 200, 'data' => array('connected' => true, 'placement' => $this->placement));
            }
        };
        $api->placement = $placement;
        $distribution = new Affilio_Distribution($api);
        $request = new class {
            public $id;
            public function get_param($key) {
                return $key === 'placement_id' ? $this->id : 7;
            }
        };
        $request->id = $placement['id'];
        $this->assertFalse(is_wp_error($distribution->publish($request)));
        $this->assertStringContainsString($placement['copy'], $api->receipt);
        $this->assertStringContainsString($placement['disclosure'], $api->receipt);
        $this->assertStringContainsString('/go/' . $placement['id'], $api->receipt);
        return $post->post_content;
    }

    public function test_publication_revert_and_restore() {
        $placement = affilio_sponsored_fixture();
        $id = $placement['id'];
        $html = $this->publish($placement);
        $this->assertStringContainsString('<aside role="region" aria-label="Sponsored"', $html);
        $this->assertStringContainsString('>Sponsored</span>', $html);
        $this->assertStringContainsString('18 verified placements · 90 days', $html);
        $this->assertStringContainsString('rel="sponsored nofollow noopener noreferrer"', $html);
        $this->assertTrue(Affilio_Distribution::rel_sponsored_from_content($html, $id));
        $css = file_get_contents(dirname(__DIR__, 2) . '/public/css/placement.css');
        $this->assertStringContainsString('var(--wp--preset--color--contrast', $css);
        $this->assertStringContainsString('font-family: inherit', $css);
        $distribution = new Affilio_Distribution(new stdClass());
        $this->assertTrue($distribution->revoke_box(7, $id));
        $this->assertSame('<p>Article.</p>', $GLOBALS['post']->post_content);
        $this->assertTrue($distribution->restore_box(7, $id));
        $this->assertSame($html, $GLOBALS['post']->post_content);
    }

    public function test_card_labels_follow_the_language_of_the_post() {
        $GLOBALS['user_locale'] = 'it_IT';
        try {
            $html = $this->publish(affilio_sponsored_fixture());
        } finally {
            unset($GLOBALS['user_locale']);
        }
        $this->assertStringContainsString('>Sponsorizzato</span>', $html);
        $this->assertStringContainsString('18 inserimenti verificati · 90 giorni', $html);
    }

    public function test_card_text_cannot_suppress_commission_disclosure() {
        $placement = affilio_sponsored_fixture();
        $placement['a2ui_surface']['createSurface']['dataModel']['headline'] = 'Affiliate link checker';
        $html = $this->publish($placement);
        $this->assertSame(1, substr_count($html, $placement['disclosure']));
    }

    public function test_plain_text_json_and_optional_badge() {
        $placement = affilio_sponsored_fixture();
        $data = &$placement['a2ui_surface']['createSurface']['dataModel'];
        unset($data['verified_badge']);
        $data['headline'] = '<script>alert(1)</script>[gallery]';
        $data['cta_label'] = '"><iframe src=x>';
        $placement['a2ui_surface'] = json_encode($placement['a2ui_surface']);
        $html = $this->publish($placement);
        $this->assertStringContainsString('&lt;script&gt;', $html);
        $this->assertStringContainsString('&lt;iframe', $html);
        $this->assertDoesNotMatchRegularExpression('/<script|<iframe|\[gallery\]|verified placement/i', $html);
    }

    public function test_invalid_payloads_use_original_paragraph() {
        $placement = affilio_sponsored_fixture();
        unset($placement['a2ui_surface']);
        $legacy = $this->publish($placement);
        $this->assertStringContainsString('(sponsored link)', $legacy);
        $this->assertStringContainsString('rel="sponsored nofollow"', $legacy);
        foreach (array(null, false, '{', '[]', array('version' => '1.0', 'createSurface' => 5)) as $bad) {
            $placement['a2ui_surface'] = $bad;
            $this->assertSame($legacy, $this->publish($placement));
        }
        foreach (array(
            'version' => '0.9',
            'createSurface.catalogId' => 'a2ui://allagio/owner-approval/v1',
            'createSurface.components.0.component' => 'Iframe',
            'createSurface.components.1.children.0' => 'root',
            'createSurface.components.2.onclick' => 'run()',
            'createSurface.components.3.text.@path' => '/headline',
            'createSurface.dataModel.headline' => array(),
            'createSurface.dataModel.summary' => 'Different copy',
            'createSurface.dataModel.verified_badge' => -1,
            'createSurface.dataModel.email' => 'private',
            'createSurface.dataModel.placement_id' => 'wrong',
            'createSurface.dataModel.disclosure_label' => 'Partner',
            'createSurface.dataModel.tracked_url' => 'javascript:alert(1)',
        ) as $path => $bad) {
            $placement = affilio_sponsored_fixture();
            $value = &$placement['a2ui_surface'];
            foreach (explode('.', $path) as $key) {
                $value = &$value[$key];
            }
            $value = $bad;
            unset($value);
            $this->assertSame($legacy, $this->publish($placement), $path);
        }
        $placement = affilio_sponsored_fixture();
        unset($placement['a2ui_surface']['createSurface']['dataModel']['disclosure_label']);
        $this->assertSame($legacy, $this->publish($placement));
        $placement = affilio_sponsored_fixture();
        $placement['a2ui_content_type'] = 'text/html';
        $this->assertSame($legacy, $this->publish($placement));
    }
}
