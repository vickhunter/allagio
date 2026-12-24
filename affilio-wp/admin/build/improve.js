(function (wp, config) {
    const root = document.getElementById('allagio-improve');
    if (!root) return;
    const { createElement: h, Fragment, useEffect, useState, createRoot } = wp.element;
    const { Button, Notice, SelectControl, Spinner, TabPanel, TextControl } = wp.components;
    const it = String(config.locale || '').toLowerCase().startsWith('it');
    const t = (en, italian) => (it ? italian : en);
    const request = (path, data) => wp.apiFetch({ path: '/affilio/v1/improve' + path, method: data ? 'POST' : 'GET', data });
    const statusNames = {
        publish: t('Published', 'Pubblicato'),
        future: t('Scheduled', 'Programmato'),
        draft: t('Draft', 'Bozza'),
        pending: t('Waiting for review', 'In attesa di revisione'),
        private: t('Private', 'Privato'),
    };

    function difference(before, after) {
        let start = 0;
        while (start < before.length && start < after.length && before[start] === after[start]) start++;
        let end = 0;
        while (end < before.length - start && end < after.length - start && before[before.length - 1 - end] === after[after.length - 1 - end]) end++;
        const cut = (text) => [text.slice(0, start), text.slice(start, text.length - end), text.slice(text.length - end)];
        return { before: cut(before), after: cut(after) };
    }

    function Preview({ rows }) {
        return h('div', { className: 'allagio-preview' }, rows.map((row, index) => {
            const parts = difference(row.before, row.after);
            return h('dl', { key: index },
                h('dt', null, t('Before', 'Prima')),
                h('dd', null, h('code', null, parts.before[0], h('del', null, parts.before[1]), parts.before[2])),
                h('dt', null, t('After', 'Dopo')),
                h('dd', null, h('code', null, parts.after[0], h('ins', null, parts.after[1]), parts.after[2])));
        }));
    }

    function Finding({ post, finding, act, busy }) {
        const [open, setOpen] = useState(!!finding.proposed);
        const live = post.status === 'publish';
        const prices = finding.type === 'stale_prices';
        const canApply = prices || finding.preview.length > 0;
        return h('li', { className: 'allagio-finding' },
            h('h3', null, finding.title),
            h('p', null, finding.detail),
            finding.proposed && h('p', { className: 'allagio-proposed' },
                h('strong', null, finding.proposed.agent ? t(finding.proposed.agent + ' suggests this.', 'Lo suggerisce ' + finding.proposed.agent + '.') : t('Your agent suggests this.', 'Lo suggerisce il tuo agente.')), ' ', finding.proposed.reason),
            open && finding.preview.length > 0 && h(Preview, { rows: finding.preview }),
            h('div', { className: 'allagio-actions' },
                !open && finding.preview.length > 0 && h(Button, { variant: 'primary', onClick: () => setOpen(true) }, t('See the change', 'Guarda la modifica')),
                (open || prices) && canApply && h(Button, { variant: 'primary', disabled: busy, onClick: () => act('apply', { key: finding.key, hash: post.hash }) },
                    prices ? t('I checked these prices', 'Ho controllato questi prezzi')
                        : live ? t('Change the live post', 'Modifica l\'articolo online') : t('Change the post', 'Modifica l\'articolo')),
                (prices || !canApply) && h(Button, { variant: 'secondary', href: post.edit_url }, t('Open the editor', 'Apri l\'editor')),
                h(Button, { variant: 'tertiary', disabled: busy, onClick: () => act('dismiss', { key: finding.key }) }, t('Ignore', 'Ignora'))));
    }

    function Post({ initial }) {
        const [post, setPost] = useState(initial);
        const [busy, setBusy] = useState(false);
        const [error, setError] = useState('');
        const act = async (action, data) => {
            setBusy(true);
            setError('');
            try {
                setPost(await request('/' + post.id + '/' + action, data));
            } catch (failure) {
                setError(failure.message);
                if (failure.code === 'affilio_conflict') request('/' + post.id).then(setPost, () => {});
            }
            setBusy(false);
        };
        const title = post.title || t('(no title)', '(senza titolo)');
        return h('section', { className: 'allagio-card', 'aria-busy': busy },
            h('header', null,
                h('h2', null, h('a', { href: post.edit_url }, title)),
                h('span', { className: 'allagio-status' }, statusNames[post.status] || post.status)),
            error && h(Notice, { status: 'error', isDismissible: false }, error),
            post.findings.length > 0
                ? h('ul', null, post.findings.map((finding) => h(Finding, { key: finding.key, post, finding, act, busy })))
                : h('p', { className: 'allagio-clear', role: 'status' }, t('Nothing left to improve here.', 'Qui non c\'è altro da migliorare.')),
            post.changes.length > 0 && h('ul', { className: 'allagio-changes', 'aria-label': t('Changes made', 'Modifiche fatte') }, post.changes.map((change) => h('li', { key: change.id },
                h('span', null,
                    new Date(change.at).toLocaleDateString(it ? 'it' : 'en-GB', { day: 'numeric', month: 'long', year: 'numeric' }), ' · ', change.title, ' · ',
                    change.via === 'agent' ? t('fixed by ', 'corretto da ') + (change.agent || t('your agent', 'il tuo agente')) : t('fixed', 'corretto')),
                h(Button, { variant: 'link', disabled: busy, onClick: () => act('undo', { change: change.id }) }, t('Undo', 'Annulla'))))));
    }

    function Posts() {
        const [state, setState] = useState({ posts: [], checked: 0, page: 0, more: true });
        const [busy, setBusy] = useState(false);
        const [error, setError] = useState('');
        const load = async () => {
            setBusy(true);
            setError('');
            try {
                const page = state.page + 1;
                const waiting = page === 1 ? (await request('?waiting=1')).posts : [];
                const answer = await request('?page=' + page);
                const known = new Set([...state.posts, ...waiting].map((post) => post.id));
                const useful = answer.posts.filter((post) => !known.has(post.id) && (post.findings.length || post.changes.length));
                setState({ posts: [...state.posts, ...waiting, ...useful], checked: state.checked + answer.posts.length, page, more: answer.more });
            } catch (failure) {
                setError(failure.message);
            }
            setBusy(false);
        };
        useEffect(() => { load(); }, []);
        return h(Fragment, null,
            h('p', { className: 'allagio-intro' }, t(
                'Allagio checks your posts on this site. Nothing is sent anywhere, and nothing changes until you approve it.',
                'Allagio controlla gli articoli dentro il tuo sito. Non invia nulla e non cambia nulla senza la tua approvazione.')),
            error && h(Notice, { status: 'error', isDismissible: false }, error),
            state.posts.map((post) => h(Post, { key: post.id, initial: post })),
            !busy && state.page > 0 && state.posts.length === 0 && h('div', { className: 'allagio-empty' },
                h('h2', null, t('Nothing to improve', 'Niente da migliorare')),
                h('p', null, config.canManage
                    ? t('Add your partners to find mentions without your link.', 'Aggiungi i tuoi partner per trovare le citazioni senza il tuo link.')
                    : t('Your posts look fine.', 'I tuoi articoli vanno bene.'))),
            h('p', { role: 'status' }, busy ? h(Spinner) : t(state.checked + ' posts checked.', state.checked + ' articoli controllati.')),
            !busy && state.more && h(Button, { variant: 'secondary', onClick: load }, error ? t('Try again', 'Riprova') : t('Check older posts', 'Controlla articoli precedenti')));
    }

    function useSettings() {
        const [settings, setSettings] = useState(null);
        const [notice, setNotice] = useState(null);
        useEffect(() => { request('/settings').then(setSettings, (failure) => setNotice({ status: 'error', text: failure.message })); }, []);
        const save = async (data) => {
            setNotice(null);
            try {
                setSettings(await request('/settings', data));
                setNotice({ status: 'success', text: t('Saved.', 'Salvato.') });
            } catch (failure) {
                setNotice({ status: 'error', text: failure.message });
            }
        };
        const message = notice && h(Notice, { status: notice.status, onRemove: () => setNotice(null) }, notice.text);
        return { settings, setSettings, save, message };
    }

    function Partners() {
        const { settings, setSettings, save, message } = useSettings();
        if (!settings) return message || h(Spinner);
        const partners = settings.partners;
        const update = (index, change) => setSettings({ ...settings, partners: partners.map((partner, position) => (position === index ? { ...partner, ...change } : partner)) });
        const add = () => setSettings({ ...settings, partners: [...partners, { name: '', type: 'affiliate', url: '', domain: '', note: '' }] });
        const types = [
            { value: 'affiliate', label: t('I earn a commission', 'Ricevo una commissione') },
            { value: 'ambassador', label: t('I am an ambassador', 'Sono ambassador') },
            { value: 'free_product', label: t('I got it for free', 'L\'ho avuto gratis') },
            { value: 'own', label: t('It is my own product', 'È un mio prodotto') },
            { value: 'other', label: t('Something else', 'Altro') },
        ];
        return h(Fragment, null,
            h('p', { className: 'allagio-intro' }, t(
                'List the companies you have a relationship with. Allagio uses this to find missing links and disclosures, and never replaces your links with others.',
                'Elenca le aziende con cui hai un rapporto. Allagio usa l\'elenco per trovare link e avvisi mancanti, e non sostituisce mai i tuoi link con altri.')),
            message,
            partners.map((partner, index) => h('fieldset', { key: partner.id || 'new-' + index, className: 'allagio-card allagio-partner' },
                h('legend', { className: 'screen-reader-text' }, partner.name || t('New partner', 'Nuovo partner')),
                h(TextControl, { __next40pxDefaultSize: true, __nextHasNoMarginBottom: true, label: t('Name', 'Nome'), value: partner.name, onChange: (name) => update(index, { name }) }),
                h(SelectControl, { __next40pxDefaultSize: true, __nextHasNoMarginBottom: true, label: t('Relationship', 'Rapporto'), value: partner.type, options: types, onChange: (type) => update(index, { type }) }),
                h(TextControl, { __next40pxDefaultSize: true, __nextHasNoMarginBottom: true, type: 'url', label: t('Your link (optional)', 'Il tuo link (facoltativo)'), value: partner.url, onChange: (url) => update(index, { url }) }),
                h(TextControl, { __next40pxDefaultSize: true, __nextHasNoMarginBottom: true, label: t('Website, like example.com', 'Sito, come example.com'), value: partner.domain, onChange: (domain) => update(index, { domain }) }),
                partner.type === 'other' && h(TextControl, { __next40pxDefaultSize: true, __nextHasNoMarginBottom: true, label: t('What readers will see', 'Cosa vedrà chi legge'), value: partner.note, onChange: (note) => update(index, { note }) }),
                h(Button, { variant: 'tertiary', isDestructive: true, onClick: () => setSettings({ ...settings, partners: partners.filter((row, position) => position !== index) }) }, t('Remove', 'Rimuovi')))),
            h('div', { className: 'allagio-actions' },
                h(Button, { variant: 'secondary', onClick: add }, t('Add a partner', 'Aggiungi un partner')),
                h(Button, { variant: 'primary', onClick: () => save({ partners }) }, t('Save partners', 'Salva i partner'))));
    }

    function Agents() {
        const { settings, setSettings, save, message } = useSettings();
        if (!settings) return message || h(Spinner);
        const { permissions, agents } = settings;
        const choices = [
            { value: 'ask', label: t('Ask me', 'Chiedi a me') },
            { value: 'alone', label: t('Agent decides', 'Decide l\'agente') },
            { value: 'never', label: t('Never', 'Mai') },
        ];
        const labels = Object.fromEntries(choices.map((choice) => [choice.value, choice.label]));
        const names = {
            mark_sponsored: t('Mark paid links as sponsored', 'Segnalare i link a pagamento come sponsorizzati'),
            add_disclosure: t('Add a disclosure', 'Aggiungere un avviso per chi legge'),
            link_mention: t('Link a partner you mention', 'Collegare un partner che citi'),
        };
        const select = (type, props) => h(SelectControl, { __next40pxDefaultSize: true, __nextHasNoMarginBottom: true, key: type, label: names[type], ...props });
        const chooseForAgent = (id, type, choice) => setSettings({
            ...settings,
            agents: agents.map((agent) => {
                if (agent.id !== id) return agent;
                const { [type]: previous, ...others } = agent.choices;
                return { ...agent, choices: choice ? { ...others, [type]: choice } : others };
            }),
        });
        return h(Fragment, null,
            h('p', { className: 'allagio-intro' }, t(
                'Choose what each of your AI agents may do in your posts. “Ask me” always means a person: the change waits under Posts until someone approves it here.',
                'Scegli cosa può fare ognuno dei tuoi agenti AI nei tuoi articoli. “Chiedi a me” significa sempre una persona: la modifica aspetta in Articoli finché qualcuno la approva qui.')),
            message,
            h('div', { role: 'group', 'aria-label': t('Every agent', 'Tutti gli agenti'), className: 'allagio-card allagio-choices' },
                h('header', null, h('h2', null, t('Every agent', 'Tutti gli agenti'))),
                Object.keys(names).map((type) => select(type, {
                    value: permissions[type], options: choices,
                    onChange: (choice) => setSettings({ ...settings, permissions: { ...permissions, [type]: choice } }),
                })),
                h('p', null, t('“Never” here applies to every agent, whatever you choose below.', '“Mai” qui vale per tutti gli agenti, qualunque sia la scelta qui sotto.'))),
            agents.map((agent) => h('div', { key: agent.id, role: 'group', 'aria-label': agent.name, className: 'allagio-card allagio-choices' },
                h('header', null, h('h2', null, agent.name), h('span', { className: 'allagio-status' }, t('Signs in as ', 'Accede come ') + agent.user)),
                Object.keys(names).map((type) => (permissions[type] === 'never'
                    ? select(type, { value: 'never', disabled: true, options: [{ value: 'never', label: t('Never, for every agent', 'Mai, per tutti gli agenti') }] })
                    : select(type, {
                        value: agent.choices[type] || '',
                        options: [{ value: '', label: t('Same as every agent: ', 'Come tutti gli agenti: ') + labels[permissions[type]] }, ...choices],
                        onChange: (choice) => chooseForAgent(agent.id, type, choice),
                    }))))),
            h('div', { className: 'allagio-actions' },
                h(Button, { variant: 'primary', onClick: () => save({ permissions, agents: Object.fromEntries(agents.map((agent) => [agent.id, agent.choices])) }) }, t('Save permissions', 'Salva i permessi'))),
            h('p', null, t('An agent can never publish a post that Allagio drafted.', 'Un agente non può mai pubblicare un articolo scritto con Allagio.')),
            h('p', null, t('To connect an agent, give it its own application password from ', 'Per collegare un agente, dagli una sua password per applicazione da '),
                h('a', { href: 'profile.php#application-passwords-section' }, t('your profile', 'il tuo profilo')), t('. It then appears here.', '. Poi comparirà qui.')));
    }

    const screens = { posts: Posts, partners: Partners, agent: Agents };
    const tabs = [
        { name: 'posts', title: t('Posts', 'Articoli') },
        { name: 'partners', title: t('Partners', 'Partner') },
        { name: 'agent', title: t('Your agents', 'I tuoi agenti') },
    ];
    createRoot(root).render(config.canManage
        ? h(TabPanel, { tabs }, (tab) => h('div', { key: tab.name, className: 'allagio-panel' }, h(screens[tab.name])))
        : h(Posts));
})(window.wp, window.AllagioStudio);
