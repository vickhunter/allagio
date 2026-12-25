( function() {
    const root = document.getElementById('affilio-discovery-root');
    if (!root) return;
    const escape = (value) => String(value ?? '').replace(/[&<>"']/g, (char) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[char]));
    const webUrl = (value) => (/^https?:\/\//i.test(String(value || '')) ? escape(value) : '');
    const affilioProxy = (method, path, body) => {
        const base = String((AffilioData && AffilioData.restBase) || '').replace(/\/$/, '');
        const payload = { method: method, path: path };
        if (body !== undefined) payload.body = body;
        return fetch(base + '/proxy', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json', 'X-WP-Nonce': AffilioData.nonce },
            body: JSON.stringify(payload),
        });
    };
    if (!AffilioData.adminKey) {
        const settings = AffilioData.settingsUrl || '/wp-admin/admin.php?page=affilio-settings';
        root.innerHTML = `<h2>Program Discovery Queue</h2><p>Admin API key is missing. Configure it in advanced settings: <a href="${escape(settings)}">Open settings</a></p>`;
        return;
    }
    root.innerHTML = '<h2>Program Discovery Queue</h2><p>Loading...</p>';

    const render = (items, pagination) => {
        let html = '<h2>Program Discovery Queue</h2>';
        html += '<input id="affilio-discovery-filter" type="text" placeholder="Filter by domain" style="margin-bottom:12px;" />';
        if (!items.length) {
            html += '<p>No items pending.</p>';
            root.innerHTML = html;
            return;
        }
        const rows = items.map(item => {
            const sample = webUrl(item.sample_url) ? `<a href="${webUrl(item.sample_url)}" target="_blank" rel="noopener noreferrer">Preview</a>` : '';
            const logo = webUrl(item.logo_url) ? `<img src="${webUrl(item.logo_url)}" alt="" style="height:20px;vertical-align:middle;" />` : '';
            const hint = item.suggested_name ? `Suggested: ${escape(item.suggested_name)}` : '';
            const reviews = (item.reviews || []).map(r => `<div style="font-size:12px;">${escape(r.status)} by ${escape(r.actor || 'system')} (${escape(r.reviewed_at)})</div>`).join('');
            return `
                <tr data-domain="${escape(item.domain)}" data-id="${escape(item.id)}">
                    <td>${logo} ${escape(item.domain)}</td>
                    <td>${sample}</td>
                    <td>${hint}</td>
                    <td>${escape(item.sites_count)}</td>
                    <td>${escape(item.status)}</td>
                    <td>
                        <button class="button" data-id="${escape(item.id)}" data-status="reviewed">Mark Reviewed</button>
                        <button class="button" data-id="${escape(item.id)}" data-status="rejected">Reject</button>
                        <button class="button" data-id="${escape(item.id)}" data-action="promote">Promote</button>
                        <button class="button" data-toggle="history" data-id="${escape(item.id)}">History</button>
                    </td>
                </tr>
                <tr class="affilio-history" data-history="${escape(item.id)}" style="display:none;">
                    <td colspan="6">${reviews || 'No history yet.'}</td>
                </tr>
            `;
        }).join('');
        html += `
            <table class="widefat" id="affilio-discovery-table">
                <thead><tr><th>Domain</th><th>Sample URL</th><th>Hint</th><th>Sites</th><th>Status</th><th>Action</th></tr></thead>
                <tbody>${rows}</tbody>
            </table>
        `;
        if (pagination) {
            html += `<div style="margin-top:12px;">
                <button class="button" id="affilio-prev" ${pagination.prev_offset === null ? 'disabled' : ''}>Prev</button>
                <span style="margin:0 8px;">Page ${escape(pagination.page)}</span>
                <button class="button" id="affilio-next" ${pagination.next_offset === null ? 'disabled' : ''}>Next</button>
            </div>`;
        }
        root.innerHTML = html;

        const filter = document.getElementById('affilio-discovery-filter');
        if (filter) {
            filter.addEventListener('input', () => {
                const q = filter.value.toLowerCase();
                root.querySelectorAll('#affilio-discovery-table tbody tr[data-domain]').forEach(row => {
                    const domain = row.getAttribute('data-domain') || '';
                    row.style.display = domain.toLowerCase().includes(q) ? '' : 'none';
                });
            });
        }

        root.querySelectorAll('button[data-toggle="history"]').forEach(btn => {
            btn.addEventListener('click', () => {
                const id = btn.getAttribute('data-id');
                const row = root.querySelector(`tr[data-history="${id}"]`);
                if (row) {
                    row.style.display = row.style.display === 'none' ? '' : 'none';
                }
            });
        });

        root.querySelectorAll('button[data-id][data-status]').forEach(btn => {
            btn.addEventListener('click', async () => {
                const id = btn.getAttribute('data-id');
                const status = btn.getAttribute('data-status');
                await affilioProxy('POST', '/program-discovery/queue/' + id + '/review', { status: status });
                location.reload();
            });
        });

        root.querySelectorAll('button[data-action="promote"]').forEach(btn => {
            btn.addEventListener('click', async () => {
                const id = btn.getAttribute('data-id');
                const row = btn.closest('tr');
                const domain = row ? row.getAttribute('data-domain') : '';
                const suggested = row ? row.querySelector('td:nth-child(3)') : null;
                const suggestedName = suggested ? (suggested.textContent || '').replace('Suggested:', '').trim() : '';
                const name = window.prompt('Program name', suggestedName || '');
                if (name === null) return;
                const company = window.prompt('Company (optional)', name || '');
                if (company === null) return;
                const category = window.prompt('Primary category (e.g., marketing, hosting)', 'other');
                if (category === null) return;
                const website = window.prompt('Website URL (optional)', domain ? `https://${domain}` : '');
                if (website === null) return;
                const signup = window.prompt('Signup URL (optional)', '');
                if (signup === null) return;
                await affilioProxy('POST', '/program-discovery/queue/' + id + '/promote', {
                    name: name,
                    company: company,
                    primary_category: category,
                    website_url: website,
                    signup_url: signup
                });
                location.reload();
            });
        });

        const prev = document.getElementById('affilio-prev');
        const next = document.getElementById('affilio-next');
        if (prev) {
            prev.addEventListener('click', () => {
                if (pagination.prev_offset !== null) loadQueue(pagination.prev_offset);
            });
        }
        if (next) {
            next.addEventListener('click', () => {
                if (pagination.next_offset !== null) loadQueue(pagination.next_offset);
            });
        }
    };

    const loadQueue = (offset = 0) => {
        affilioProxy('GET', '/program-discovery/queue?offset=' + offset + '&limit=50')
            .then(r => r.json())
            .then(data => render(data.queue || [], data.pagination))
            .catch(() => { root.innerHTML = '<h2>Program Discovery Queue</h2><p>Failed to load queue.</p>'; });
    };

    loadQueue(0);
} )();
