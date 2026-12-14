(() => {
    document.documentElement.classList.add('js');
    const still = matchMedia('(prefers-reduced-motion: reduce)').matches;

    /* ---------- The header gets the logo once the big one is out of view ---------- */
    new IntersectionObserver(([e]) => document.querySelector('.site-header').classList.toggle('past-logo', !e.isIntersecting), { rootMargin: '-56px 0px 0px' })
        .observe(document.querySelector('.lockup .wordmark'));

    /* ---------- Back to top, without leaving #top in the address ---------- */
    document.querySelectorAll('a[href="#top"]').forEach((a) => a.addEventListener('click', (e) => {
        e.preventDefault();
        scrollTo({ top: 0, behavior: still ? 'auto' : 'smooth' });
        if (location.hash) history.replaceState(null, '', location.pathname + location.search);
    }));

    /* ---------- Copy buttons ---------- */
    document.querySelectorAll('.copy').forEach((b) => b.addEventListener('click', async () => {
        const pre = b.previousElementSibling;
        try {
            await navigator.clipboard.writeText(pre.textContent);
            b.textContent = 'Copied';
        } catch {
            getSelection().selectAllChildren(pre);
            b.textContent = 'Press Ctrl+C';
        }
        setTimeout(() => b.textContent = 'Copy', 2000);
    }));

    /* ---------- Tabs (WAI-ARIA pattern); without JS every panel shows ---------- */
    document.querySelectorAll('[role=tablist]').forEach((list) => {
        const tabs = [...list.querySelectorAll('[role=tab]')];
        const select = (tab, focus) => {
            tabs.forEach((t) => {
                const on = t === tab;
                t.setAttribute('aria-selected', on);
                t.tabIndex = on ? 0 : -1;
                document.getElementById(t.getAttribute('aria-controls')).hidden = !on;
            });
            if (focus) tab.focus();
            list.dispatchEvent(new CustomEvent('tabchange'));
        };
        list.addEventListener('click', (e) => {
            const tab = e.target.closest('[role=tab]');
            if (tab) select(tab);
        });
        list.addEventListener('keydown', (e) => {
            const i = tabs.indexOf(document.activeElement), n = tabs.length;
            const to = { ArrowRight: (i + 1) % n, ArrowLeft: (i - 1 + n) % n, Home: 0, End: n - 1 }[e.key];
            if (i < 0 || to === undefined) return;
            e.preventDefault();
            select(tabs[to], true);
        });
        select(tabs[0]);
    });

    /* ---------- Faces: play what is in view, and draw its progress on the bar ---------- */
    const faces = document.querySelector('.faces-tabs');
    let visible = false, paused = still; // a visitor's own pause sticks
    const videos = [...document.querySelectorAll('.face video')];
    const sync = () => videos.forEach((v) => {
        const shown = !v.closest('.face').hidden;
        if (shown && visible && !paused) v.play().catch(() => {});
        else v.pause();
        if (!shown) v.currentTime = 0;
    });
    videos.forEach((v) => {
        const tab = document.getElementById(v.closest('.face').getAttribute('aria-labelledby'));
        const draw = () => {
            tab.style.setProperty('--played', v.duration ? v.currentTime / v.duration : 0);
            if (!v.paused) requestAnimationFrame(draw);
        };
        v.removeAttribute('controls');
        v.tabIndex = 0;
        v.setAttribute('role', 'button');
        v.title = 'Play or pause';
        const toggle = () => { paused = !v.paused; visible = true; sync(); };
        v.addEventListener('click', toggle);
        v.addEventListener('keydown', (e) => { if (e.key === ' ' || e.key === 'Enter') { e.preventDefault(); toggle(); } });
        ['play', 'pause', 'seeked'].forEach((n) => v.addEventListener(n, draw));
    });
    faces.addEventListener('tabchange', () => { if (!still) paused = false; sync(); });
    new IntersectionObserver((entries) => { visible = entries[entries.length - 1].isIntersecting; sync(); }, { threshold: 0.25 })
        .observe(document.querySelector('#faces .faces-tabs').parentElement);
})();
