<?php

function affilio_sponsored_fixture() {
    $data = json_decode(file_get_contents(__DIR__ . '/sponsored-data.json'), true);
    return array(
        'id' => $data['placement_id'],
        'offer_id' => $data['offer_id'],
        'surface_url' => 'https://blog.example/post',
        'copy' => $data['summary'],
        'disclosure' => 'Affiliate disclosure: I may earn a commission through this link.',
        'receipt' => array('tracked_link' => '/v1/go/' . $data['placement_id']),
        'a2ui_content_type' => 'application/a2ui+json',
        'a2ui_surface' => array(
            'version' => '1.0',
            'createSurface' => array(
                'surfaceId' => 'letterfold-placement',
                'catalogId' => 'a2ui://allagio/sponsored-placement/v1',
                'components' => json_decode(file_get_contents(__DIR__ . '/../../includes/sponsored-components.json'), true),
                'dataModel' => $data,
            ),
        ),
    );
}
