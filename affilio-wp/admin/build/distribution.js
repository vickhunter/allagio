function affilioEmptyOfferMessage(result, copy) {
    const text = copy || {};
    const below = text.belowRelevance || 'No suitable offer: the closest scores %1$d/100, and at least %2$d is needed.';
    const none = text.noEligibleOffers || 'No suitable offers right now.';
    if (result && result.reason === 'below_relevance') {
        return below.replace('%1$d', String(result.best_score)).replace('%2$d', String(result.threshold));
    }
    return none;
}

(() => {
    'use strict';
    const root = document.getElementById('affilio-distribution-root');
    if (!root) return;
    const italian = String(AffilioDistribution.locale || '').toLowerCase().startsWith('it');
    const t = (en, it) => italian ? it : en;
    const states = {
        pending: t('To review', 'Da rivedere'),
        approved: t('Approved', 'Approvato'),
        committed: t('Ready to insert', 'Pronto da inserire'),
        revoked: t('Withdrawn', 'Ritirato'),
        published: t('Published', 'Pubblicato'),
    };
    const escape = value => String(value ?? '').replace(/[&<>"']/g, char => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[char]));
    const call = async (path = '', method = 'GET', body) => {
        const response = await fetch(AffilioDistribution.restBase.replace(/\/$/,'') + '/distribution' + path, {method,headers:{'X-WP-Nonce':AffilioDistribution.nonce,'Content-Type':'application/json'},...(body === undefined ? {} : {body:JSON.stringify(body)})});
        const data = await response.json().catch(() => ({}));
        if (!response.ok) throw new Error(data.message || t('Request failed. Please retry.', 'Richiesta non riuscita. Riprova.'));
        return data;
    };
    const message = (text, bad = false) => {
        const element = document.getElementById('distribution-message');
        if (!element) return;
        element.textContent = text;
        element.className = bad ? 'distribution-error' : '';
        if (bad) element.setAttribute('aria-hidden', 'true');
        else element.removeAttribute('aria-hidden');
    };
    const clearFieldError = () => root.querySelectorAll('.distribution-field-error').forEach(node => node.remove());
    const showFieldError = (anchor, text) => {
        message(text, true);
        if (!anchor) return;
        const slot = document.createElement('p');
        slot.className = 'distribution-field-error';
        slot.setAttribute('role', 'alert');
        slot.tabIndex = -1;
        slot.id = 'distribution-field-error';
        slot.textContent = text;
        anchor.insertAdjacentElement('afterend', slot);
        const described = (anchor.getAttribute('aria-describedby') || '').split(/\s+/).filter(Boolean);
        if (!described.includes(slot.id)) anchor.setAttribute('aria-describedby', described.concat(slot.id).join(' '));
        slot.focus({preventScroll:true});
        slot.scrollIntoView({block:'center', inline:'nearest'});
    };
    const markNext = () => {
        root.querySelectorAll('[data-primary-action]').forEach(element => element.removeAttribute('data-primary-action'));
        root.querySelectorAll('.button-primary').forEach(element => element.classList.remove('button-primary'));
        const pick = root.querySelector('[data-connect-owner]')
            || root.querySelector('[data-publish]')
            || root.querySelector('[data-needs-review]')
            || root.querySelector('[data-find] button')
            || root.querySelector('a.button')
            || root.querySelector('[data-next-note]');
        if (!pick) return;
        pick.setAttribute('data-primary-action', '');
        pick.classList.add('button-primary');
    };
    const run = async (button, task) => {
        button.disabled = true; message(''); clearFieldError();
        try { await task(); } catch (error) { showFieldError(button, error.message); }
        finally { if (button.isConnected) button.disabled = false; }
    };
    let status;
    let articles;
    const refreshPlacements = async () => {
        const {placements} = await call('/placements');
        const inbox = document.getElementById('distribution-inbox');
        inbox.innerHTML = placements.length ? placements.map(placement => {
            const article = articles.find(item => item.url === placement.surface_url);
            const reported = placement.receipt?.publication_status === 'publisher_reported';
            const removed = placement.removed_at ? `${t('Removed', 'Rimosso')} ${String(placement.removed_at).slice(0, 10)}` : '';
            const needsReview = !removed && !reported && placement.status !== 'approved' && placement.status !== 'committed';
            const revert = !removed && placement.revert_url ? `<a class="button" href="${escape(placement.revert_url)}">${t('Remove placement', 'Rimuovi inserimento')}</a>` : '';
            return `<section><div class="distribution-row"><h3>${escape(article?.title || placement.surface_url)}</h3><span class="distribution-pill">${escape(removed || (reported ? states.published : states[placement.status] || placement.status))}</span></div><p>${escape(placement.copy)}</p><p>${escape(placement.reason)}</p><div class="distribution-actions"><a class="button" ${needsReview ? 'data-needs-review' : ''} href="${escape(status.owner_url + '/placements/' + placement.id)}" target="_blank" rel="noopener noreferrer">${t('Review text and terms', 'Rivedi testo e condizioni')} ↗</a>${article && (placement.status === 'approved' || placement.status === 'committed') && !reported && !removed ? `<button class="button" data-publish="${placement.id}" data-post="${article.id}">${t('Insert approved recommendation', 'Inserisci il consiglio approvato')}</button>` : ''}${reported && !removed ? `<a href="${escape(placement.surface_url)}" target="_blank" rel="noopener noreferrer">${t('View article', 'Vedi articolo')} ↗</a>` : ''}${revert}</div></section>`;
        }).join('') : `<section><h3>${t('No placements yet.', 'Ancora nessun inserimento.')}</h3><p>${t('Choose an article to find relevant offers. You approve the recommendation before it is inserted.', 'Scegli un articolo per trovare offerte pertinenti. Approvi tu il consiglio prima che venga inserito.')}</p></section>`;
        inbox.querySelectorAll('[data-publish]').forEach(button => button.addEventListener('click',() => run(button,async () => { await call('/publish','POST',{placement_id:button.dataset.publish,post_id:Number(button.dataset.post)}); await refreshPlacements(); message(t('Published. The approved recommendation and disclosure are in your article.', 'Pubblicato. Il consiglio approvato e l\'avviso per chi legge sono nel tuo articolo.')); })));
        markNext();
    };
    const render = async () => {
        status = await call();
        root.innerHTML = '<p id="distribution-message" role="status" aria-live="polite"></p>';
        if (!status.site_connected) { root.insertAdjacentHTML('beforeend',`<section><h2>${t('Connect your site first.', 'Prima collega il tuo sito.')}</h2><a class="button" href="${escape(status.settings_url)}">${t('Open setup', 'Apri la configurazione')}</a></section>`); markNext(); return; }
        if (!status.native_available) { root.insertAdjacentHTML('beforeend',`<section><h2>${t('This service does not offer placements.', 'Questo servizio non offre inserimenti.')}</h2><p>${t('Scanning and affiliate tools still work.', 'L\'analisi e gli strumenti di affiliazione continuano a funzionare.')}</p></section>`); return; }
        if (!status.publisher_connected) {
            root.insertAdjacentHTML('beforeend',`<section><h2>${t('Connect your publisher account.', 'Collega il tuo account publisher.')}</h2><p>${t('Sign in once to review placements for this site and connect your agent.', 'Accedi una volta per rivedere gli inserimenti di questo sito e collegare il tuo agente.')}</p><button class="button" data-connect-owner>${t('Connect publisher account', 'Collega account publisher')}</button><p data-owner-link></p><button class="button" data-refresh>${t('Refresh connection', 'Aggiorna collegamento')}</button></section>`);
            root.querySelector('[data-connect-owner]').addEventListener('click',event => run(event.currentTarget,async () => {
                const data = await call('/connect','POST',{});
                const link = root.querySelector('[data-owner-link]');
                const anchor = document.createElement('a'); anchor.href = data.connect_url; anchor.target = '_blank'; anchor.rel = 'noopener noreferrer'; anchor.textContent = t('Sign in and confirm this site ↗', 'Accedi e conferma questo sito ↗'); anchor.className = 'button'; link.replaceChildren(anchor);
                message(t('Open the connection link, confirm this site, then refresh. The link expires in ten minutes.', 'Apri il link di collegamento, conferma questo sito, poi aggiorna. Il link scade tra dieci minuti.'));
                markNext();
            }));
            root.querySelector('[data-refresh]').addEventListener('click',event => run(event.currentTarget,render));
            markNext();
            return;
        }
        ({articles} = await call('/articles'));
        root.insertAdjacentHTML('beforeend',`<section><div class="distribution-row"><h2>${t('Your publisher account is connected.', 'Il tuo account publisher è collegato.')}</h2><a href="${escape(status.owner_url + '/earnings')}" target="_blank" rel="noopener noreferrer">${t('Earnings', 'Guadagni')} ↗</a></div><p>${t('Find offers that fit an article. You approve first, then insert.', 'Trova offerte adatte a un articolo. Prima approvi, poi inserisci.')}</p>${articles.length ? `<form data-find><label>${t('Published article', 'Articolo pubblicato')}<select name="post_id">${articles.map(article => `<option value="${article.id}">${escape(article.title)}</option>`).join('')}</select></label><button class="button">${t('Find relevant offers', 'Trova offerte pertinenti')}</button></form><div id="distribution-results"></div>` : `<p data-next-note>${t('Publish your first article to find relevant offers.', 'Pubblica il tuo primo articolo per trovare offerte pertinenti.')}</p>`}</section><div class="distribution-row"><h2>${t('Your placements', 'I tuoi inserimenti')}</h2><button class="button" data-refresh-inbox>${t('Refresh approvals', 'Aggiorna approvazioni')}</button></div><div id="distribution-inbox"></div>`);
        root.querySelector('[data-refresh-inbox]').addEventListener('click',event => run(event.currentTarget,refreshPlacements));
        root.querySelector('[data-find]')?.addEventListener('submit',event => {
            event.preventDefault(); const form = event.currentTarget; const postID = Number(new FormData(form).get('post_id'));
            run(form.querySelector('button'),async () => {
                const data = await call('/opportunities','POST',{post_id:postID});
                const opportunities = data.opportunities || [];
                const results = document.getElementById('distribution-results');
                results.innerHTML = opportunities.length ? opportunities.map(offer => `<section><h3>${escape(offer.product_name)}</h3><p>${escape(offer.reason)}</p><p>${escape(offer.commission_value)}${offer.commission_type === 'percentage' ? '%' : ' ' + escape(offer.currency)} ${t('per first paid checkout', 'sul primo acquisto pagato')} · ${t('refund wait', 'attesa per i rimborsi')}: ${offer.refund_window_days} ${t('days', 'giorni')}</p><form data-offer="${offer.offer_id}"><label>${t('Recommendation text', 'Testo del consiglio')}<textarea name="copy" minlength="10" maxlength="4000" required>${escape(t('Consider NAME if it solves the problem described in this article.', 'Valuta NAME se risolve il problema descritto in questo articolo.').replace('NAME', () => offer.product_name))}</textarea></label><button class="button">${t('Prepare for review', 'Prepara per la revisione')}</button></form></section>`).join('') : `<p>${escape(affilioEmptyOfferMessage(data, AffilioDistribution))}</p>`;
                results.querySelectorAll('[data-offer]').forEach(proposal => proposal.addEventListener('submit',event => {
                    event.preventDefault();
                    run(proposal.querySelector('button'),async () => { await call('/prepare','POST',{post_id:postID,offer_id:proposal.dataset.offer,copy:new FormData(proposal).get('copy')}); await refreshPlacements(); message(t('Placement prepared. Open Review text and terms to approve it, then refresh approvals here.', 'Inserimento preparato. Apri Rivedi testo e condizioni per approvarlo, poi aggiorna le approvazioni qui.')); });
                }));
            });
        });
        await refreshPlacements();
    };
    const showLoadFailure = error => {
        root.innerHTML = `<p id="distribution-message" class="distribution-error" aria-hidden="true"></p><p class="distribution-field-error" role="alert" tabindex="-1">${escape(error.message)}</p><button class="button button-primary" data-primary-action data-retry>${t('Retry', 'Riprova')}</button>`;
        const alert = root.querySelector('[role="alert"]');
        alert.focus();
        root.querySelector('[data-retry]').addEventListener('click', () => { root.textContent = t('Loading…', 'Caricamento…'); render().catch(showLoadFailure); });
    };
    root.textContent = t('Loading…', 'Caricamento…');
    render().catch(showLoadFailure);
})();
