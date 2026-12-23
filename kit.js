// kit.js: header, settings layout and small helpers shared by Akvarelo, Akvokluzo and the appliance.
// Served by the Go package webkit, which embeds it into each tool.
//
// A page puts <header class="topbar" data-page="…"></header> first in the
// body and loads kit.js and then its tool's nav.js right after it, which
// calls Kit.header({...}). The header is there before the first paint.
//
// All URLs are relative, so a tool works on / as well as below a path
// such as /akvarelo/ behind the appliance's proxy.
(() => {
  'use strict';

  // When the login session ends, the proxy in front (Authelia) answers API
  // calls with a redirect to its login page, which fetch reports as a bare
  // network error. Stop at the redirect and reload: the reload shows the
  // login and comes back here.
  const plainFetch = window.fetch.bind(window);
  window.fetch = async (input, init = {}) => {
    const url = new URL(typeof input === 'string' ? input : input.url, location.href);
    if (url.origin !== location.origin || init.redirect) return plainFetch(input, init);
    const res = await plainFetch(input, { ...init, redirect: 'manual' });
    if (res.type === 'opaqueredirect') {
      location.reload();
      return new Promise(() => {});
    }
    return res;
  };

  const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) =>
    ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

  const $ = (id) => document.getElementById(id);

  const num = (n) => (n ?? 0).toLocaleString('en-US');

  // bytes: 1234567 -> "1.2 MB" (steps of 1000).
  const bytes = (n) => {
    const u = ['B', 'kB', 'MB', 'GB', 'TB', 'PB'];
    let i = 0;
    for (n = Number(n) || 0; n >= 1000 && i < u.length - 1; i++) n /= 1000;
    return `${n.toFixed(i && n < 10 ? 1 : 0)} ${u[i]}`;
  };

  const ago = (t) => {
    if (!t) return '';
    const s = (Date.now() - new Date(t)) / 1000;
    if (s < 90) return 'just now';
    if (s < 5400) return `${Math.round(s / 60)} min ago`;
    if (s < 129600) return `${Math.round(s / 3600)} h ago`;
    return `${Math.round(s / 86400)} d ago`;
  };

  // api calls a JSON API and returns the answer (null for 204); errors
  // carry the server's message. opts: raw sends body as it is (a file),
  // keepalive lets the request outlive the page.
  async function api(method, url, body, opts = {}) {
    const json = body !== undefined && !opts.raw;
    const res = await fetch(url, {
      method,
      headers: json ? { 'Content-Type': 'application/json' } : {},
      body: json ? JSON.stringify(body) : body,
      keepalive: !!opts.keepalive,
    });
    if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || res.statusText || `error ${res.status}`);
    return res.status === 204 ? null : res.json();
  }

  // toast shows a short message in the page's #toast (or the element id).
  function toast(msg, id = 'toast') {
    const t = $(id);
    t.textContent = msg;
    t.hidden = false;
    clearTimeout(t._h);
    t._h = setTimeout(() => { t.hidden = true; }, 4000);
  }

  // showErr shows err in the element id; without err it hides the element.
  function showErr(id, err) {
    $(id).textContent = err ? err.message : '';
    $(id).hidden = !err;
  }

  // Line icons on a 24 x 24 grid; kit.css draws them (.icon).
  const ICONS = {
    gear: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>',
    moon: '<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9z"/>',
    logout: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="m16 17 5-5-5-5"/><path d="M21 12H9"/>',
    apps: '<rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/>',
    download: '<path d="M12 3v12M7 10l5 5 5-5M4 20h16"/>',
    upload: '<path d="M12 15V3M7 8l5-5 5 5M4 20h16"/>',
    start: '<path d="M8 5l11 7-11 7z"/>',
    stop: '<rect x="6" y="6" width="12" height="12" rx="1.5"/>',
    restart: '<path d="M20 12a8 8 0 1 1-2.3-5.7L20 8.5M20 3.5v5h-5"/>',
    logs: '<path d="M5 6h14M5 10h14M5 14h14M5 18h8"/>',
  };
  const icon = (name) => `<svg class="icon" viewBox="0 0 24 24" aria-hidden="true">${ICONS[name]}</svg>`;

  // iconBtn is a button with only an icon; title is its tooltip and its
  // name for screen readers. attrs: more attributes, already escaped.
  const iconBtn = (name, title, attrs = '', cls = '') =>
    `<button type="button" class="icon-btn ${cls}" ${attrs} title="${esc(title)}" aria-label="${esc(title)}">${icon(name)}</button>`;

  // The tools' logos, for their header and the appliance's launcher.
  const LOGOS = {
    akvarelo: `
    <circle cx="128" cy="128" r="92" fill="none" stroke="currentColor" stroke-opacity=".45" stroke-width="4" stroke-dasharray="10 11" stroke-linecap="round"/>
    <circle cx="128" cy="128" r="58" fill="none" stroke="currentColor" stroke-opacity=".3" stroke-width="3" stroke-dasharray="7 9" stroke-linecap="round"/>
    <g stroke="#7d8ea8" stroke-width="9" stroke-linecap="round" fill="none">
      <path d="M96 150 L184 92"/><path d="M96 150 L178 176"/><path d="M96 150 L74 64"/>
    </g>
    <circle cx="96" cy="150" r="26" fill="#60a5fa"/>
    <circle cx="184" cy="92" r="18" fill="#34d399"/>
    <circle cx="178" cy="176" r="16" fill="#fbbf24"/>
    <circle cx="74" cy="64" r="13" fill="#f0abfc"/>`,
    akvokluzo: `
    <circle cx="128" cy="128" r="92" fill="none" stroke="currentColor" stroke-opacity=".45" stroke-width="4" stroke-dasharray="10 11" stroke-linecap="round"/>
    <g stroke="#7d8ea8" stroke-width="9" stroke-linecap="round" fill="none">
      <path d="M58 128 H118"/><path d="M138 100 H198"/><path d="M138 156 H198"/>
    </g>
    <rect x="118" y="70" width="20" height="116" rx="6" fill="#f87171"/>
    <circle cx="70" cy="128" r="18" fill="#60a5fa"/>
    <circle cx="190" cy="100" r="14" fill="#34d399"/>
    <circle cx="190" cy="156" r="14" fill="#fbbf24"/>`,
    appliance: `
    <circle cx="128" cy="128" r="92" fill="none" stroke="currentColor" stroke-opacity=".45" stroke-width="4" stroke-dasharray="10 11" stroke-linecap="round"/>
    <rect x="70" y="78" width="116" height="34" rx="8" fill="#60a5fa"/>
    <rect x="70" y="122" width="116" height="34" rx="8" fill="#34d399"/>
    <rect x="70" y="166" width="116" height="20" rx="6" fill="#fbbf24"/>`,
  };
  const logo = (name, cls = '') => (LOGOS[name] ? `<svg class="${cls}" viewBox="0 0 256 256" aria-hidden="true">${LOGOS[name]}
  </svg>` : '');

  // header renders the top bar.
  //   name      tool name ("Akvarelo")
  //   logo      which of the LOGOS
  //   pages     [[id, href, label], ...] for the page tabs; one page: none
  //   settings  href of the tool's settings page, or null
  //   health    URL answering {version, mode?, home?, logout?}: home is
  //             the launcher's URL (behind the appliance), shown as apps
  //             icon; logout the login proxy's logout URL
  let foundHome;
  const home = new Promise((ok) => { foundHome = ok; }); // the launcher's URL, null without one
  function header(cfg) {
    const head = document.querySelector('header.topbar[data-page]');
    if (!head) return;
    const page = head.dataset.page;
    const pages = cfg.pages || [];
    const first = pages.length ? pages[0][1] : './';
    head.innerHTML = `
      <a class="home" href="${esc(first)}">${logo(cfg.logo, 'brand-mark')}<h1>${esc(cfg.name)}</h1></a>
      ${pages.length > 1 ? `<nav>${pages.map(([id, href, label]) =>
        `<a href="${esc(href)}"${id === page ? ' class="on" aria-current="page"' : ''}>${esc(label)}</a>`).join('')}</nav>` : ''}
      <span class="spacer"></span>
      <span class="tools">
        <a class="icon-btn" id="btn-apps" hidden title="All apps" aria-label="All apps">${icon('apps')}</a>
        ${cfg.settings ? `<a class="icon-btn${page === 'settings' ? ' on' : ''}" id="btn-settings" href="${esc(cfg.settings)}" title="Settings" aria-label="Settings">${icon('gear')}</a>` : ''}
        <button type="button" class="icon-btn" id="btn-theme" title="Switch light / dark" aria-label="Switch light / dark"></button>
        <a class="icon-btn" id="btn-logout" hidden title="Log out" aria-label="Log out">${icon('logout')}</a>
      </span>`;

    const ver = document.createElement('div');
    ver.className = 'ver-tag';
    ver.id = 'mode-line';
    document.body.appendChild(ver);

    if (cfg.health) {
      fetch(cfg.health).then((r) => r.json()).then((h) => {
        ver.textContent = 'v' + h.version + (h.mode === 'demo' ? ' · demo data' : '');
        if (h.setup_done === false) return; // appliance before its setup: no launcher, no login
        foundHome(h.home || null);
        if (h.home) {
          const apps = head.querySelector('#btn-apps');
          apps.href = h.home;
          apps.hidden = false;
        }
        if (h.logout) {
          const out = head.querySelector('#btn-logout');
          out.href = h.logout;
          out.hidden = false;
        }
      }).catch(() => {});
    }

    theme();
  }

  // dark reports the theme in effect: the chosen one, else the system's.
  const dark = () => (document.documentElement.dataset.theme ||
    (matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark')) === 'dark';

  // theme wires the theme button. The choice is one for all tools on this
  // host and applies to every open tab at once. A page that draws with the
  // colours itself (canvas) listens for the document event kit:theme. The
  // key is also read by a line in each page's head, before the first paint.
  const THEME = 'kit:theme';
  function theme() {
    const btn = document.getElementById('btn-theme');
    const show = () => {
      btn.innerHTML = icon(dark() ? 'moon' : 'sun');
      document.dispatchEvent(new Event('kit:theme'));
    };
    btn.addEventListener('click', () => {
      const t = dark() ? 'light' : 'dark';
      document.documentElement.dataset.theme = t;
      localStorage.setItem(THEME, JSON.stringify(t));
      show();
    });
    window.addEventListener('storage', (ev) => {
      if (ev.key !== THEME || !ev.newValue) return;
      document.documentElement.dataset.theme = JSON.parse(ev.newValue);
      show();
    });
    matchMedia('(prefers-color-scheme: light)').addEventListener('change', show);
    show();
  }

  // settings turns a page into the settings layout: a list of the
  // sections on the left with a search field, one section on the right.
  //
  //   <div class="settings">
  //     <aside class="set-nav"></aside>
  //     <main class="set-body">
  //       <section class="set-section" id="networks" data-title="Networks"
  //                data-keywords="prefix gateway">…</section> …
  //
  // The section comes from the location hash (#networks, also
  // #devices&addr=…); searching shows every section whose text matches.
  // onShow(id) runs when a section is shown.
  //
  // Behind the appliance the list holds the sections of all programs, the
  // same on every settings page (see peers).
  function settings(opts = {}) {
    const nav = document.querySelector('.set-nav');
    const sections = [...document.querySelectorAll('.set-section')];
    if (!nav || !sections.length) return;
    nav.innerHTML = `<input type="search" id="set-search" placeholder="Search settings" autocomplete="off">
      <nav id="set-links" aria-label="Settings"></nav><p class="set-empty" id="set-none" hidden>Nothing found.</p>`;
    const links = nav.querySelector('#set-links');
    let group = null;
    for (const s of sections) {
      if (s.dataset.group && s.dataset.group !== group) {
        group = s.dataset.group;
        links.insertAdjacentHTML('beforeend', `<div class="set-group">${esc(group)}</div>`);
      }
      const title = s.dataset.title || (s.querySelector('h2') || {}).textContent || s.id;
      links.insertAdjacentHTML('beforeend', `<a href="#${esc(s.id)}" data-id="${esc(s.id)}">${esc(title)}</a>`);
    }
    const own = [...links.children];
    // allSections shows the list of all programs around this page's links.
    const allSections = (list) => {
      const here = list.find((p) => p.settings === location.pathname);
      if (!here || list.length < 2) return;
      const parts = [];
      for (const p of list) {
        const head = document.createElement('div');
        head.className = 'set-group';
        head.textContent = p.name;
        parts.push(head);
        if (p === here) { parts.push(...own.filter((e) => e.matches('a'))); continue; }
        for (const s of p.sections) {
          const a = document.createElement('a');
          a.href = `${p.settings}#${s.id}`;
          a.textContent = s.title;
          a.dataset.text = `${p.name} ${s.title} ${s.text}`.toLowerCase();
          parts.push(a);
        }
      }
      links.replaceChildren(...parts);
      show();
    };
    const search = nav.querySelector('#set-search');
    const current = () => {
      const id = location.hash.slice(1).split('&')[0];
      return sections.some((s) => s.id === id) ? id : sections[0].id;
    };
    const clearMarks = () => {
      for (const m of document.querySelectorAll('mark.kit-hit')) m.replaceWith(...m.childNodes);
    };
    const mark = (root, q) => {
      const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, {
        acceptNode: (n) => (n.parentElement.closest('script, style, option, textarea, mark') ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT),
      });
      const hits = [];
      for (let n = walk.nextNode(); n; n = walk.nextNode()) {
        if (n.nodeValue.toLowerCase().includes(q)) hits.push(n);
      }
      for (const n of hits) {
        const i = n.nodeValue.toLowerCase().indexOf(q);
        const r = document.createRange();
        r.setStart(n, i); r.setEnd(n, i + q.length);
        const m = document.createElement('mark'); m.className = 'kit-hit';
        r.surroundContents(m);
      }
    };
    let shown = null;
    const show = () => {
      clearMarks();
      const q = search.value.trim().toLowerCase();
      let any = false;
      for (const s of sections) {
        const text = ((s.dataset.title || '') + ' ' + (s.dataset.keywords || '') + ' ' + s.textContent).toLowerCase();
        const on = q ? text.includes(q) : s.id === current();
        s.hidden = !on;
        any = any || on;
        const a = links.querySelector(`a[data-id="${s.id}"]`);
        a.hidden = !!q && !on;
        a.classList.toggle('on', !q && s.id === current());
        if (on && q) mark(s, q);
      }
      for (const a of links.querySelectorAll('a[data-text]')) {
        a.hidden = !!q && !a.dataset.text.includes(q);
        any = any || (!!q && !a.hidden);
      }
      nav.querySelector('#set-none').hidden = any;
      const id = q ? null : current();
      if (id && id !== shown && opts.onShow) opts.onShow(id);
      shown = id;
    };
    search.addEventListener('input', show);
    links.addEventListener('click', () => { if (search.value) { search.value = ''; } setTimeout(show); });
    window.addEventListener('hashchange', show);
    show();
    peers(allSections);
  }

  // peers calls fn with the settings pages of all programs behind the
  // appliance: [{name, settings, sections: [{id, title, text}]}]. The
  // sections are read from the pages themselves. The last answer is used
  // at once, so the list does not grow while the page is looked at.
  async function peers(fn) {
    const base = await home;
    if (!base) return;
    const KEY = 'kit:peers';
    const old = sessionStorage.getItem(KEY);
    if (old) fn(JSON.parse(old));
    try {
      const apps = (await api('GET', `${base}api/appliance/apps`)).filter((a) => a.settings);
      const list = await Promise.all([{ name: 'Appliance', settings: `${base}settings/` }, ...apps].map(async (p) => {
        const res = await fetch(p.settings).catch(() => null);
        if (!res || !res.ok) return null; // stopped: not in the list
        const doc = new DOMParser().parseFromString(await res.text(), 'text/html');
        return { name: p.name, settings: p.settings, sections: [...doc.querySelectorAll('.set-section')].map((s) => ({
          id: s.id,
          title: s.dataset.title || s.querySelector('h2')?.textContent || s.id,
          text: `${s.dataset.keywords || ''} ${s.textContent.replace(/\s+/g, ' ')}`,
        })) };
      }));
      const now = JSON.stringify(list.filter(Boolean));
      if (now !== old) {
        sessionStorage.setItem(KEY, now);
        fn(JSON.parse(now));
      }
    } catch { /* no launcher there: the own sections stay */ }
  }

  // <button data-icon="download"> in a page gets its icon here.
  document.addEventListener('DOMContentLoaded', () => {
    for (const el of document.querySelectorAll('[data-icon]')) el.innerHTML = icon(el.dataset.icon);
  });

  window.Kit = { header, settings, icon, iconBtn, logo, $, esc, num, bytes, ago, api, toast, showErr };
})();
