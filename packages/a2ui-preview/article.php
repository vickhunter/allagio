<?php
$plugin = dirname(__DIR__, 2) . '/affilio-wp';
require $plugin . '/tests/d033-harness.php';
require $plugin . '/tests/fixtures/sponsored.php';
require $plugin . '/includes/class-affilio-distribution.php';
$placement = affilio_sponsored_fixture();
$id = $placement['id'];
$card = Affilio_A2UI::render($placement, $id, Affilio_Distribution::local_go_href($id));
if (!$card) {
    throw new RuntimeException('The Sponsored fixture must render.');
}
?>
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>The weekly reading ritual · The Sunday Edit</title>
  <style>
    <?php readfile($plugin . '/public/css/placement.css'); ?>

    :root {
      --wp--preset--color--base: #faf6e9;
      --wp--preset--color--contrast: #313d32;
      --wp--preset--font-family--system: system-ui, sans-serif;
    }
    body { margin: 0; background: #fffdf7; color: #302e26; font: 1.125rem/1.65 Georgia, serif; }
    main { padding: 0 1.25rem 2rem; max-width: 40rem; margin: auto; }
    header { text-align: center; padding: 1.25rem; border-bottom: 1px solid #ccc5b2; font: italic bold 1.5rem Georgia, serif; }
    h1 { margin: 0.5rem 0 1rem; font-size: clamp(2.3rem, 6vw, 3.4rem); letter-spacing: -0.04em; line-height: 1.05; }
    .meta { margin: 2.5rem 0 0; font: 600 0.8125rem/1.5 system-ui, sans-serif; color: #695233; }
  </style>
</head>
<body>
  <header>The Sunday Edit</header>
  <main>
    <article>
      <p class="meta">Field notes · 4 min read</p>
      <h1>The weekly reading ritual</h1>
      <p>By Friday afternoon, a week of thoughtful essays had slipped below the fold in my inbox. I wanted a way to read them with the same attention I give the Sunday paper.</p>
      <h2>Set aside one hour</h2>
      <p>I put a pot of coffee on, turn off notifications and open the three pieces I saved during the week. The rest can wait.</p>
      <?php echo $card . "\n"; ?>
      <p>Before closing the last tab, I write down one thing worth remembering. That single sentence is usually enough to bring the whole essay back.</p>
    </article>
  </main>
</body>
</html>
