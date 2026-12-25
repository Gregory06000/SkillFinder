// Les dernières fuites publiées, même chez des services que l'utilisateur ne
// surveille pas encore.

import { app, call } from '../api.js';
import { h } from '../dom.js';
import { accounts, ago, fold, lower, sentence } from '../text.js';
import { added, busy, button, excerpt, icon, mark, origin, render, send, title } from '../ui.js';

const PAGE = 30;
let items = null;
let loaded = ''; // vérification à laquelle correspond la liste
let failed = '';
let search = '';
let french = false;
let shown = PAGE;

async function load() {
  const version = app.state.monitor.last ?? 'aucune';
  if (loaded === version) return;
  loaded = version;
  try {
    items = await call('GET', 'news');
    failed = '';
  } catch (error) {
    failed = error.message;
  }
  render();
}

export function news() {
  load();
  const wanted = fold(search.trim());
  const list = (items ?? []).filter((n) => (!french || n.lang === 'fr') && (!wanted || fold(`${n.title} ${n.domain ?? ''} ${n.summary ?? ''}`).includes(wanted)));
  return h('div', { class: 'wrap page' },
    title('Fuites récentes'),
    h('p', null, 'Les dernières fuites publiées dans le monde. Un service que vous utilisez y figure ? Ajoutez-le à votre liste.'),
    h('div', { class: 'row tools' },
      h('input', { type: 'search', 'aria-label': 'Rechercher une fuite', placeholder: 'Rechercher', oninput: (e) => { search = e.target.value; shown = PAGE; render(); } }),
      h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: french, onchange: (e) => { french = e.target.checked; shown = PAGE; render(); } }), 'En français seulement')),
    failed && h('p', { class: 'note', role: 'alert' }, failed),
    !items && !failed && h('p', { class: 'empty', role: 'status' }, 'Chargement…'),
    items && !list.length && h('p', { class: 'empty' }, items.length ? 'Aucune fuite ne correspond à votre recherche.' : 'Rien à afficher pour l’instant : les sources n’ont pas encore répondu.'),
    h('ul', { class: 'news' }, list.slice(0, shown).map(entry)),
    list.length > shown && button('Afficher la suite', { class: 'button quiet', onclick: () => { shown += PAGE; render(); } }));
}

/** Nom du service touché, sans les précisions ajoutées par la source. */
const victim = (n) => n.title.replace(/\s*[([].*$/, '').split(/\s+[:–—-]\s+/)[0].trim() || n.title;

function entry(n) {
  const key = `watch-${n.source}-${n.title}`;
  const press = n.kind === 'press';
  const name = victim(n);
  const alert = app.state.alerts.find((a) => a.reports.some((r) => r.source === n.source && r.title === n.title && r.published === n.published));
  const watched = app.state.services.some((s) => (n.domain && s.domain === n.domain) || fold(s.name) === fold(name));
  return h('li', { class: 'news-item', 'data-key': `${n.source}-${n.url ?? n.title}-${n.published}` },
    mark(press ? 'off' : n.level),
    h('div', null,
      h('h2', { lang: n.lang === 'en' && press ? 'en' : null }, n.title),
      n.data?.length > 0 && h('p', null, sentence(n.data.slice(0, 5).map((d, i) => (i ? lower(d.label) : d.label)))),
      n.summary && !n.data?.length && h('p', { lang: n.lang === 'en' ? 'en' : null }, excerpt(n.summary)),
      h('p', { class: 'small' }, [`Publié ${ago(n.published)}`, n.records > 0 && accounts(n.records), n.domain].filter(Boolean).join(' · ')),
      origin(n, '')),
    // Un article de presse n'a pas toujours pour titre le nom du service touché.
    alert ? h('a', { class: 'button quiet', href: `#/alertes/${alert.id}` }, 'Voir l’alerte') : !press && (watched ? h('span', { class: 'watched' }, icon('check'), 'Dans votre liste')
      : button('Surveiller', { class: 'button quiet', disabled: busy(key), onclick: () => send(key, 'POST', 'services', { name, domain: n.domain ?? '' }, ({ vague }) => added(name, vague)) }, 'plus')));
}
