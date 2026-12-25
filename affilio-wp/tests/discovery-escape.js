const assert = require('assert');
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const source = fs.readFileSync(path.join(__dirname, '../admin/build/discovery.js'), 'utf8');
const attack = '"><img src=x onerror=alert(1)>';
const root = { innerHTML: '', querySelectorAll: () => [] };
const item = {
    id: attack, domain: attack, suggested_name: attack, sites_count: attack, status: attack,
    sample_url: 'javascript:alert(1)', logo_url: 'https://logo.example/a.png' + attack,
    reviews: [{ status: attack, actor: attack, reviewed_at: attack }],
};

vm.runInNewContext(source, {
    AffilioData: { adminKey: 'set', restBase: '', nonce: '' },
    document: { getElementById: (id) => (id === 'affilio-discovery-root' ? root : null) },
    fetch: async () => ({ json: async () => ({ queue: [item], pagination: { page: attack, prev_offset: null, next_offset: null } }) }),
});

setTimeout(() => {
    assert.ok(root.innerHTML.includes('&lt;img src=x'), 'the queue was not rendered');
    assert.ok(!root.innerHTML.includes('<img src=x'), 'service text became markup');
    assert.ok(!root.innerHTML.includes('javascript:'), 'a script address became a link');
    console.log('The discovery queue shows service text as text.');
}, 20);
