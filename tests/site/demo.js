// The simulated Brunton behind docs/demo/: build-site.py puts this in front of
// the app's real page (web/index.html). It answers /api/* in the browser,
// searches the same catalogs as the app, and installs nothing.
(() => {
    const HOME = '/home/you/.local/', DAY = 864e5, ago = (days) => new Date(Date.now() - days * DAY).toISOString();
    const GOOGLE = /*GOOGLE*/[]; // from googleEntries in main.go
    const VERSION = /*VERSION*/{};

    // --- pretend installs ---
    const installed = (id, name, version, days, more) => ({ id, name, version, format: '', icons: ['scalable/apps/' + id + '.svg'], installed_at: ago(days), updated_at: ago(days / 3),
        sha256: [...id.repeat(64)].slice(0, 64).map((c, i) => ((c.charCodeAt(0) * 7 + i * 5) % 16).toString(16)).join(''), ...more });
    let apps = [
        installed('android-studio', 'Android Studio', '2026.2.3.6', 40, { format: 'tar', binary: 'app/bin/studio', catalog: 'google', catalog_id: 'android-studio', source_url: 'https://developer.android.com/studio', update: { method: 'manual' }, comment: 'The official IDE for Android' }),
        installed('blender', 'Blender', '5.0', 75, { format: 'tar', binary: 'app/blender', update: { method: 'manual' }, comment: '3D modeling, animation, rendering and more' }),
        installed('joplin', 'Joplin', '3.7.24', 12, { appimage_filename: 'Joplin-3.7.24.AppImage', size: 214e6, source_url: 'https://github.com/laurent22/joplin/releases', update: { method: 'self', mechanism: 'electron-updater' }, comment: 'Notes and to-do lists' }),
        installed('krita', 'Krita', '5.3.1', 58, { appimage_filename: 'krita-5.3.1-x86_64.AppImage', size: 388e6, source_url: 'https://krita.org/en/download/', update: { method: 'manual' }, comment: 'Digital painting' }),
        installed('obsidian', 'Obsidian', '1.14.0', 21, { appimage_filename: 'Obsidian-1.14.0.AppImage', size: 138e6, catalog: 'official', catalog_id: 'Obsidian', source_url: 'https://github.com/obsidianmd/obsidian-releases/releases', update: { method: 'manual' }, comment: 'Connected notes in Markdown files' }),
    ];
    const newer = { obsidian: '1.15.1' }; // what "Update" finds
    const details = (a) => {
        const bundle = a.format === 'tar', dir = HOME + 'share/brunton/' + a.id + '/';
        return { app: dir + (bundle ? 'app' : a.appimage_filename), size: a.size, missing: false, binary: bundle ? dir + a.binary : '', menuEntry: HOME + `share/applications/${a.id}.desktop`,
            launchers: [HOME + 'bin/' + a.id], icons: a.icons.map((i) => HOME + 'share/icons/hicolor/' + i), comment: a.comment };
    };

    // --- the real catalogs, read the way the app reads them ---
    const realFetch = window.fetch.bind(window);
    const AM = 'https://raw.githubusercontent.com/ivan-hc/AM/main/programs/x86_64';
    const text = (html) => new DOMParser().parseFromString(html || '', 'text/html').body.textContent.replace(/\s+/g, ' ').trim();
    const get = async (url) => { const r = await realFetch(url); if (!r.ok) throw new Error(r.status); return r; };
    let loading;
    const catalogs = () => loading ??= Promise.allSettled([
        get('https://appimage.github.io/feed.json').then((r) => r.json()).then((d) => d.items.filter((i) => i.name).map((i) => ({
            name: i.name, catalog: 'official', html: i.description, author: String(i.authors?.[0]?.name ?? ''), license: i.license || '',
            github: i.links?.find((l) => l.type === 'GitHub')?.url.replace('https://github.com/', '').replace(/\/$/, ''), page: i.links?.find((l) => l.type === 'Download')?.url }))),
        get(AM + '-appimages').then((r) => r.text()).then((t) => t.split('\n').map((l) => l.match(/^\s*◆\s*(.+?) : (.*)$/)).filter(Boolean).map((m) => ({ name: m[1].trim(), catalog: 'am', description: m[2].trim() }))),
    ]).then(([official, am]) => {
        if (official.status === 'rejected' && am.status === 'rejected') { loading = null; throw new Error('The demo could not load the catalogs. Check your connection and try again.'); }
        return [...(official.value || []), ...GOOGLE, ...(am.value || [])];
    });
    const describe = (a) => a.description ??= text(a.html);
    const search = async (q, hub) => {
        q = q.toLowerCase();
        const score = (a) => { const n = a.name.toLowerCase(); return n === q ? 4 : n.startsWith(q) ? 3 : n.includes(q) ? 2 : (a.description ?? a.html ?? '').toLowerCase().includes(q) ? 1 : 0; };
        return (await catalogs()).filter((a) => !hub || a.catalog === hub).map((a) => [score(a), a]).filter(([s]) => s)
            .sort(([s, a], [t, b]) => t - s || (a.name < b.name ? -1 : a.name > b.name ? 1 : 0)).map(([, a]) => ({ name: a.name, catalog: a.catalog, description: a.catalog === 'official' ? describe(a) : a.description }));
    };
    const LATER = 'Brunton finds the latest download for your computer when you install it.';
    const info = async (ref) => {
        const [, hub, name] = ref.match(/^(?:(official|google|am):)?(.*)$/), same = (x) => String(x).toLowerCase() === name.toLowerCase();
        const mine = apps.find((a) => (same(a.id) || same(a.name)) && (!hub || !a.catalog || a.catalog === hub));
        if (mine) return { installed: true, name: mine.name, app: mine, details: details(mine) };
        const order = ['official', 'google', 'am'];
        const a = (await catalogs()).filter((x) => same(x.name) && (!hub || x.catalog === hub)).sort((x, y) => order.indexOf(x.catalog) - order.indexOf(y.catalog))[0];
        if (!a) throw new Error(`no app called ${name}`);
        let repo = a.github, release;
        try {
            if (a.catalog === 'am') repo = (await get(AM + '/' + encodeURIComponent(a.name)).then((r) => r.text())).match(/SITE\d*=["']?([\w.-]+\/[\w.-]+)/)?.[1];
            if (repo && /^[\w.-]+\/[\w.-]+$/.test(repo)) {
                const r = await get(`https://api.github.com/repos/${repo}/releases/latest`).then((x) => x.json());
                const files = r.assets.filter((x) => /\.appimage$/i.test(x.name) && !/aarch64|arm64|armv7|armhf|armel|i[36]86/i.test(x.name));
                if (files.length) release = { version: r.tag_name, assets: files.map((x) => ({ name: x.name, url: x.browser_download_url, size: x.size })) };
            }
        } catch { /* GitHub allows few requests per visitor: fall back to the note */ }
        return { installed: false, name: a.name, catalog: a.catalog, description: describe(a), author: a.author, license: a.license, github: a.github,
            release: release || { version: '', assets: [] }, installUrl: release?.assets[0].url || LATER };
    };

    const pause = (ms) => new Promise((r) => setTimeout(r, ms));
    const update = async (id) => {
        const a = apps.find((x) => x.id === id);
        if (a.update.method === 'self') return 'self';
        if (!newer[id]) return 'current';
        a.appimage_filename = a.appimage_filename.replace(a.version, newer[id]);
        Object.assign(a, { version: newer[id], updated_at: ago(0) });
        delete newer[id];
        return 'updated';
    };
    const answer = async (path, query, body) => {
        switch (path) {
            case 'ls': return structuredClone(apps);
            case 'version': return VERSION;
            case 'search': return search(query.get('q'), query.get('hub'));
            case 'info': return structuredClone(await info(query.get('app')));
            case 'refresh': { loading = null; const all = await catalogs(), n = (c) => all.filter((a) => a.catalog === c).length; return { official: n('official'), google: n('google'), am: n('am') }; }
            case 'rm': await pause(900); apps = apps.filter((a) => a.id !== body.target); return {};
            case 'update':
                await pause(2600);
                if (!body.all) return { status: await update(body.target) };
                return Promise.all(apps.map(async (a) => ({ id: a.id, name: a.name, status: await update(a.id) })));
            case 'self-update': return { available: false };
            default: return { ok: true };
        }
    };
    window.fetch = async (input, init = {}) => {
        const url = new URL(input, location.href);
        if (!url.pathname.startsWith('/api/')) return realFetch(input, init);
        try { return Response.json(await answer(url.pathname.slice(5), url.searchParams, init.body ? JSON.parse(init.body) : {})); }
        catch (e) { return Response.json({ error: e.message }, { status: 400 }); }
    };

    // --- installing is where the demo ends ---
    document.addEventListener('click', (e) => {
        const button = e.target.closest('[data-act=install], [data-act=get-brunton]');
        if (!button) return;
        e.stopImmediatePropagation();
        const name = button.dataset.name, arm = /aarch64|arm64/i.test(navigator.userAgent + navigator.platform);
        const cmd = `mkdir -p ~/.local/bin && curl -fsSL -o ~/.local/bin/brunton https://github.com/fevangelou/brunton/releases/latest/download/brunton-linux-${arm ? 'arm64' : 'amd64'} && chmod +x ~/.local/bin/brunton`;
        sheet(name ? `Install ${name} for real` : 'Get Brunton', `<p>${name ? 'This is a demo, so nothing was installed. ' : ''}Brunton is free and takes a few seconds to set up on any Linux computer. Run this in a terminal, no root needed:</p>
            ${command(cmd)}<p>Then start the real thing with <span class="mono">brunton gui</span>.</p>`, CLOSE + '<a class="btn solid" href="../#install">More ways to install</a>');
    }, true);
})();
