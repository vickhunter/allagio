const assert = require('assert');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const sourcePath = path.join(__dirname, '../admin/build/distribution.js');
const source = fs.readFileSync(sourcePath, 'utf8');
const context = {
    document: { getElementById() { return null; } },
    console,
};
vm.createContext(context);
vm.runInContext(source, context, { filename: 'distribution.js' });

const italian = {
    belowRelevance: 'Nessuna offerta adatta: la più vicina ha rilevanza %1$d/100, serve almeno %2$d.',
    noEligibleOffers: 'Nessuna offerta idonea al momento.',
};
const below = { reason: 'below_relevance', best_score: 6, threshold: 25 };

assert.strictEqual(typeof context.affilioEmptyOfferMessage, 'function', 'affilioEmptyOfferMessage is missing');
assert.strictEqual(context.affilioEmptyOfferMessage(below), 'No suitable offer: the closest scores 6/100, and at least 25 is needed.');
assert.strictEqual(context.affilioEmptyOfferMessage(below, italian), 'Nessuna offerta adatta: la più vicina ha rilevanza 6/100, serve almeno 25.');
assert.strictEqual(context.affilioEmptyOfferMessage({ reason: 'no_eligible_offers' }, italian), 'Nessuna offerta idonea al momento.');

const admin = fs.readFileSync(path.join(__dirname, '../includes/class-affilio-admin.php'), 'utf8');
Object.values(italian).forEach((text) => assert.ok(admin.includes(text) || source.includes(text), 'the Italian text is missing: ' + text));
assert.ok(source.includes('Valuta NAME se risolve il problema descritto in questo articolo.'), 'the default recommendation has no Italian text');

console.log('Distribution empty state explains no_match in English and Italian.');
