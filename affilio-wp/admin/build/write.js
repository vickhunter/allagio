(function (wp, config) {
    const root = document.getElementById('allagio-write');
    if (!root) return;
    const { createElement: h, Fragment, useState, createRoot } = wp.element;
    const { Button, CheckboxControl, Notice, SelectControl, Spinner, TextControl, TextareaControl } = wp.components;
    const it = String(config.locale || '').toLowerCase().startsWith('it');
    const t = (en, italian) => (it ? italian : en);
    const field = { __next40pxDefaultSize: true, __nextHasNoMarginBottom: true };
    const request = (step, data) => wp.apiFetch({ path: '/affilio/v1/write/' + step, method: 'POST', data });

    function BriefForm({ brief, change }) {
        const kinds = [
            { value: 'review', label: t('Review', 'Recensione') },
            { value: 'comparison', label: t('Comparison', 'Confronto') },
            { value: 'tutorial', label: t('Tutorial', 'Tutorial') },
            { value: 'article', label: t('Article', 'Articolo') },
        ];
        const languages = Object.entries(config.languages).map(([value, label]) => ({ value, label }));
        return h(Fragment, null,
            h(TextControl, { ...field, label: t('What is the post about?', 'Di cosa parla l\'articolo?'), value: brief.topic, onChange: (topic) => change({ topic }) }),
            h('div', { className: 'allagio-row' },
                h(SelectControl, { ...field, label: t('Type', 'Tipo'), value: brief.kind, options: kinds, onChange: (kind) => change({ kind }) }),
                h(SelectControl, { ...field, label: t('Language', 'Lingua'), value: brief.language, options: languages, onChange: (language) => change({ language }) })),
            h(TextareaControl, { ...field, rows: 6, label: t('What do you know first-hand?', 'Cosa sai per esperienza diretta?'),
                help: t('What you tried, for how long, what went wrong, numbers you measured.', 'Cosa hai provato, per quanto tempo, cosa è andato storto, i numeri che hai misurato.'),
                value: brief.notes, onChange: (notes) => change({ notes }) }),
            h(CheckboxControl, { ...field, label: t('I have not tested these products', 'Non ho provato questi prodotti'),
                help: t('The post will say so to readers.', 'L\'articolo lo dirà a chi legge.'),
                checked: brief.untested, onChange: (untested) => change({ untested }) }),
            h(TextareaControl, { ...field, rows: 3, label: t('Sources, one https address per line', 'Fonti, un indirizzo https per riga'),
                help: t('Up to ' + config.sourceLimit + '. Prices and facts are checked against these pages.', 'Al massimo ' + config.sourceLimit + '. Prezzi e dati vengono confrontati con queste pagine.'),
                value: brief.sources, onChange: (sources) => change({ sources }) }),
            h(CheckboxControl, { ...field, label: t('Match the style of my last two posts', 'Usa lo stile dei miei ultimi due articoli'), checked: brief.style, onChange: (style) => change({ style }) }));
    }

    function Questions({ answers, change }) {
        return h(Fragment, null,
            h('p', null, t('Your answers make the post yours. Skip any that do not apply.', 'Le risposte rendono l\'articolo davvero tuo. Salta quelle che non servono.')),
            answers.map((row, index) => h(TextareaControl, { ...field, key: index, rows: 3, label: row.question, value: row.answer,
                onChange: (answer) => change(answers.map((other, position) => (position === index ? { ...other, answer } : other))) })));
    }

    function Outline({ outline, change }) {
        const sections = outline.sections;
        const update = (index, part) => change({ ...outline, sections: sections.map((section, position) => (position === index ? { ...section, ...part } : section)) });
        const move = (index, by) => {
            const next = sections.slice();
            next.splice(index + by, 0, next.splice(index, 1)[0]);
            change({ ...outline, sections: next });
        };
        return h(Fragment, null,
            h(TextControl, { ...field, label: t('Title', 'Titolo'), value: outline.title, onChange: (title) => change({ ...outline, title }) }),
            h('ol', { className: 'allagio-outline' }, sections.map((section, index) => h('li', { key: index },
                h(TextControl, { ...field, label: t('Heading', 'Titolo della sezione'), value: section.heading, onChange: (heading) => update(index, { heading }) }),
                h(TextControl, { ...field, label: t('What it says', 'Cosa dice'), value: section.point, onChange: (point) => update(index, { point }) }),
                h('div', { className: 'allagio-actions' },
                    h(Button, { variant: 'tertiary', disabled: index === 0, onClick: () => move(index, -1) }, t('Move up', 'Sposta su')),
                    h(Button, { variant: 'tertiary', disabled: index === sections.length - 1, onClick: () => move(index, 1) }, t('Move down', 'Sposta giù')),
                    h(Button, { variant: 'tertiary', isDestructive: true, onClick: () => change({ ...outline, sections: sections.filter((other, position) => position !== index) }) }, t('Remove', 'Rimuovi')))))),
            h(Button, { variant: 'secondary', onClick: () => change({ ...outline, sections: [...sections, { heading: '', point: '' }] }) }, t('Add a section', 'Aggiungi una sezione')));
    }

    function Result({ result, restart }) {
        const missing = result.claims.filter((claim) => claim.status === 'missing');
        const reasons = {
            figure: t('This figure is not in your notes or sources.', 'Questo dato non è nelle note o nelle fonti.'),
            experience: t('This speaks about your experience. Is it true?', 'Qui si parla della tua esperienza. È vero?'),
        };
        const rows = [
            ...missing.map((claim) => ({ text: claim.text, why: t('No source backs this claim.', 'Nessuna fonte conferma questa affermazione.') })),
            ...result.check.map((row) => ({ text: row.text, why: reasons[row.why] })),
        ];
        const backed = result.claims.length - missing.length;
        return h(Fragment, null,
            h('h2', null, t('Your draft is ready to review', 'La bozza è pronta da rivedere')),
            h('p', null, t(backed + ' of ' + result.claims.length + ' claims were found in your notes or sources.', backed + ' affermazioni su ' + result.claims.length + ' trovate nelle note o nelle fonti.')),
            result.removed > 0 && h('p', null, t(result.removed + ' sentences that claimed a test you did not do were removed.', 'Frasi rimosse perché parlavano di una prova che non hai fatto: ' + result.removed + '.')),
            rows.length > 0 && h(Fragment, null,
                h('h3', null, t('Check before you publish', 'Da controllare prima di pubblicare')),
                h('ul', { className: 'allagio-checks' }, rows.map((row, index) => h('li', { key: index }, h('q', null, row.text), h('span', null, row.why))))),
            h('div', { className: 'allagio-actions' },
                h(Button, { variant: 'primary', href: result.edit_url }, t('Open the draft', 'Apri la bozza')),
                h(Button, { variant: 'tertiary', onClick: restart }, t('Write another', 'Scrivi un altro articolo'))));
    }

    const emptyBrief = { topic: '', kind: 'review', language: config.language, notes: '', untested: false, sources: '', style: false };

    function Writer() {
        const [step, setStep] = useState('brief');
        const [brief, setBrief] = useState(emptyBrief);
        const [answers, setAnswers] = useState([]);
        const [outline, setOutline] = useState(null);
        const [result, setResult] = useState(null);
        const [busy, setBusy] = useState(false);
        const [error, setError] = useState('');
        const payload = () => ({ ...brief, sources: brief.sources.split(/\s+/).filter(Boolean), answers });
        const run = async (name, data, done) => {
            setBusy(true);
            setError('');
            try {
                done(await request(name, data));
            } catch (failure) {
                setError(failure.message);
            }
            setBusy(false);
        };
        const next = {
            brief: () => run('questions', { ...payload(), answers: [] }, (answer) => {
                setAnswers(answer.questions.map((question) => ({ question, answer: '' })));
                setStep('questions');
            }),
            questions: () => run('outline', payload(), (answer) => {
                setOutline({ title: answer.title, sections: answer.sections });
                setStep('outline');
            }),
            outline: () => run('draft', { ...payload(), outline }, (answer) => {
                setResult(answer);
                setStep('result');
            }),
        };
        const labels = {
            brief: t('Continue', 'Continua'),
            questions: t('Suggest an outline', 'Proponi una scaletta'),
            outline: t('Write the draft', 'Scrivi la bozza'),
        };
        const back = { questions: 'brief', outline: 'questions' };
        const restart = () => {
            setStep('brief');
            setBrief(emptyBrief);
            setAnswers([]);
            setOutline(null);
            setResult(null);
        };
        if (!config.aiReady) {
            return h('div', { className: 'allagio-card allagio-empty' },
                h('h2', null, t('Connect an AI provider first', 'Collega prima un servizio AI')),
                h('p', null, t('Allagio writes with the AI provider you choose for WordPress. It needs WordPress 7.0 or later.', 'Allagio scrive con il servizio AI che scegli per WordPress. Serve WordPress 7.0 o successivo.')),
                config.connectorsUrl
                    ? h(Button, { variant: 'primary', href: config.connectorsUrl }, t('Open Connectors', 'Apri Connettori'))
                    : h('p', null, t('Ask an administrator to add one.', 'Chiedi a un amministratore di aggiungerlo.')));
        }
        return h('div', { className: 'allagio-card allagio-writer', 'aria-busy': busy },
            error && h(Notice, { status: 'error', isDismissible: false }, error),
            step === 'brief' && h(BriefForm, { brief, change: (part) => setBrief({ ...brief, ...part }) }),
            step === 'questions' && h(Questions, { answers, change: setAnswers }),
            step === 'outline' && h(Outline, { outline, change: setOutline }),
            step === 'result' && h(Result, { result, restart }),
            step !== 'result' && h(Fragment, null,
                h('div', { className: 'allagio-actions' },
                    h(Button, { variant: 'primary', disabled: busy || !brief.topic.trim(), onClick: next[step] }, labels[step]),
                    back[step] && h(Button, { variant: 'tertiary', disabled: busy, onClick: () => setStep(back[step]) }, t('Back', 'Indietro')),
                    busy && h(Spinner)),
                h('p', { className: 'allagio-note', role: 'status' }, busy
                    ? t('This can take a minute.', 'Può volerci un minuto.')
                    : t('Your text goes to the AI provider connected to this site, not to Allagio. The result is a draft: only you can publish it.', 'Il testo va al servizio AI collegato a questo sito. Allagio non lo riceve. Il risultato è una bozza: solo tu puoi pubblicarla.'))));
    }

    createRoot(root).render(h(Writer));
})(window.wp, window.AllagioStudio);
