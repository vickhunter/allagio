(function (wp, config) {
    if (!wp || !wp.plugins || !wp.editor || !wp.editor.PluginDocumentSettingPanel) return;
    const { createElement: h, Fragment, useEffect, useState } = wp.element;
    const { PluginDocumentSettingPanel, PluginPrePublishPanel } = wp.editor;
    const it = String(config.locale || '').toLowerCase().startsWith('it');
    const t = (en, italian) => (it ? italian : en);

    function Checks({ post }) {
        const claims = post.claims || { claims: [], check: [] };
        const doubts = [...claims.claims.filter((claim) => claim.status === 'missing'), ...claims.check];
        if (!post.findings.length && !doubts.length) {
            return h('p', null, t('Nothing to improve in the saved version.', 'Niente da migliorare nella versione salvata.'));
        }
        return h(Fragment, null,
            post.findings.length > 0 && h(Fragment, null,
                h('ul', null, post.findings.map((finding) => h('li', { key: finding.key }, finding.title))),
                h('p', null, h('a', { href: config.improveUrl }, t('See and fix', 'Guarda e correggi')))),
            doubts.length > 0 && h(Fragment, null,
                h('p', null, h('strong', null, t('Check that these are true:', 'Controlla che sia vero:'))),
                h('ul', null, doubts.map((row, index) => h('li', { key: index }, row.text)))));
    }

    function Panel() {
        const { id, saving, modified } = wp.data.useSelect((select) => {
            const editor = select('core/editor');
            return { id: editor.getCurrentPostId(), saving: editor.isSavingPost(), modified: editor.getCurrentPostAttribute('modified') };
        }, []);
        const [post, setPost] = useState(null);
        useEffect(() => {
            if (!id || saving) return;
            wp.apiFetch({ path: '/affilio/v1/improve/' + id }).then(setPost, () => setPost(null));
        }, [id, saving, modified]);
        if (!post) return null;
        const checks = h(Checks, { post });
        return h(Fragment, null,
            h(PluginDocumentSettingPanel, { name: 'allagio-checks', title: 'Allagio' }, checks),
            h(PluginPrePublishPanel, { title: 'Allagio', initialOpen: true }, checks));
    }

    wp.plugins.registerPlugin('allagio-checks', { render: Panel });
})(window.wp, window.AllagioStudio);
