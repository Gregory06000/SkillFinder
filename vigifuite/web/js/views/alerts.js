// Liste des alertes, puis détail d'une alerte et de ses étapes.

import { app } from '../api.js';
import { h } from '../dom.js';
import { guide } from '../guides.js';
import { accounts, ago, day, lower, mask, plural, sentence, upper } from '../text.js';
import { LEVELS, badge, busy, button, icon, mark, openAlerts, out, required, send, target, title } from '../ui.js';

const FILTERS = [
  ['open', 'À traiter', 'Aucune alerte à traiter. VigiFuite vous préviendra si une nouvelle fuite touche l’un de vos services.'],
  ['resolved', 'Traitées', 'Les alertes dont vous avez fait toutes les étapes apparaîtront ici.'],
  ['ignored', 'Écartées', 'Les alertes qui ne vous concernent pas apparaîtront ici.'],
];

export function alerts(status = 'open') {
  const count = (id) => app.state.alerts.filter((a) => a.status === id).length;
  const list = status === 'open' ? openAlerts()
    : app.state.alerts.filter((a) => a.status === status).sort((a, b) => (b.closedAt ?? '').localeCompare(a.closedAt ?? ''));
  return h('div', { class: 'wrap page' },
    title('Alertes'),
    h('nav', { class: 'tabs', 'aria-label': 'Filtrer les alertes' }, FILTERS.map(([id, label]) =>
      h('a', { href: id === 'open' ? '#/alertes' : `#/alertes/${id === 'resolved' ? 'traitees' : 'ecartees'}`, 'aria-current': id === status ? 'page' : null }, `${label} (${count(id)})`))),
    list.length ? h('ul', { class: 'alerts' }, list.map((a) => alertRow(a, true)))
      : h('p', { class: 'empty' }, FILTERS.find(([id]) => id === status)[2]));
}

/** Une alerte en une ligne : quoi, quand, où j'en suis. */
export function alertRow(a, named = false) {
  const steps = required(a);
  const done = steps.filter((s) => s.doneAt).length;
  const state = a.status === 'open' ? `${plural(done, 'étape faite', 'étapes faites')} sur ${steps.length}` : a.status === 'resolved' ? 'Traitée' : a.auto ? 'Écartée : votre adresse n’y figure pas' : 'Écartée';
  return h('li', { 'data-key': a.id }, h('a', { class: 'alert-row', href: `#/alertes/${a.id}`, 'data-level': a.level, 'data-status': a.status },
    mark(a.level),
    h('span', null,
      h('strong', null, named ? a.subject : a.leaks > 1 ? 'Fuites passées' : a.past ? 'Fuite passée' : 'Fuite récente'),
      h('span', null, summary(a)),
      h('span', { class: 'small' }, [a.date && upper(when(a)), a.records > 0 && accounts(a.records), a.trustLabel].filter(Boolean).join(' · '))),
    h('span', { class: 'alert-state' }, state), icon('next')));
}

const when = (a) => `${a.leaks > 1 ? `${a.leaks} fuites, la dernière ` : ''}${a.exact ? (a.leaks > 1 ? 'le ' : '') : 'publiée le '}${day(a.date)}`;

function summary(a) {
  if (!a.data.length) return 'Données touchées encore inconnues';
  const list = a.data.slice(0, 4).map((d) => lower(d.label));
  if (a.data.length > 4) list.push(plural(a.data.length - 4, 'autre type', 'autres types'));
  return upper(sentence(list));
}

export function alert(id) {
  const a = app.state.alerts.find((x) => x.id === id);
  if (!a) return h('div', { class: 'wrap page' }, title('Cette alerte n’existe plus'), h('p', null, h('a', { href: '#/alertes' }, 'Voir les alertes')));
  const open = a.status === 'open';
  return [
    h('section', { class: 'bulletin slim', 'data-level': open ? a.level : 0, 'aria-labelledby': 'alerte' }, h('div', { class: 'wrap' }, h('div', { class: 'bulletin-text' },
      h('a', { class: 'back', href: '#/alertes' }, icon('back'), 'Alertes'),
      h('h1', { id: 'alerte', tabindex: '-1' }, a.past ? `${a.subject} a déjà subi ${a.leaks > 1 ? `${a.leaks} fuites` : 'une fuite'}` : `Fuite de données chez ${a.subject}`),
      h('p', { class: 'lead' }, open ? advice(a) : a.status === 'resolved' ? `Alerte traitée ${ago(a.closedAt)}.` : a.auto ? 'Alerte écartée : votre adresse e-mail ne figure pas dans les données examinées.' : `Alerte écartée ${ago(a.closedAt)}.`)),
      h('div', { class: 'bulletin-mark' }, mark(open ? a.level : 0)))),
    h('div', { class: 'wrap columns' },
      h('section', { 'aria-labelledby': 'etapes' }, h('h2', { id: 'etapes' }, 'Que faire ?'),
        h('ol', { class: 'steps' }, a.steps.map((s) => step(a, s))),
        a.serviceId && !a.links.home && h('p', { class: 'note' }, h('a', { href: `#/services/${a.serviceId}` }, 'Indiquez le site de ce service'), ' pour obtenir ici des liens vers les bonnes pages.'),
        h('div', { class: 'row' }, outcome(a))),
      h('aside', { 'aria-labelledby': 'faits' }, h('h2', { id: 'faits' }, 'Ce que l’on sait'), facts(a), a.reports.map(report))),
  ];
}

function advice(a) {
  if (a.found) return 'Votre adresse e-mail figure dans cette fuite. Suivez les étapes ci-dessous.';
  if (a.absent) return 'Votre adresse e-mail ne figure pas dans les données examinées. Ces étapes ne sont que des précautions.';
  if (a.past) return `${a.leaks > 1 ? 'Ces fuites sont anciennes' : 'Cette fuite est ancienne'}. Cochez ce que vous avez déjà fait depuis.`;
  return 'Rien ne dit que votre compte est concerné, mais mieux vaut agir maintenant. Suivez les étapes dans l’ordre.';
}

function step(a, s) {
  const key = `step-${a.id}-${s.id}`;
  const id = `etape-${s.id}`;
  const link = s.action && target(a.links, s.action);
  const more = s.guide && guide(s.guide);
  return h('li', { class: s.doneAt ? 'step done' : 'step', 'data-key': s.id },
    h('input', { type: 'checkbox', id, checked: Boolean(s.doneAt), disabled: busy(key), onchange: (e) => send(key, 'PUT', `alerts/${a.id}/steps/${s.id}`, { done: e.target.checked }) }),
    h('div', null,
      h('label', { for: id }, s.title, s.optional && h('span', { class: 'help' }, ' (facultatif)')),
      h('p', null, s.detail),
      s.action === 'twofa' && a.links.twofa.listed && h('p', { class: 'small' }, `Disponible : ${a.links.twofa.methods.join(', ')}.`),
      s.action === 'twofa' && !a.links.twofa.listed && !link?.direct && h('p', { class: 'small' }, 'Non recensée pour ce service : vérifiez dans les paramètres de votre compte.'),
      s.action === 'deletion' && a.links.deletion.difficulty && h('p', { class: 'small' }, `Suppression ${a.links.deletion.difficulty}.`),
      s.doneAt && h('p', { class: 'small' }, `Fait ${ago(s.doneAt)}.`),
      (link || more) && h('div', { class: 'row' },
        link && out(link.url, link.direct ? 'Ouvrir la page' : `Ouvrir ${link.url.replace('https://', '')}`, { class: s.doneAt || s.optional ? 'button quiet' : 'button' }),
        more && h('a', { href: `#/fiches/${more.id}` }, `En savoir plus : ${lower(more.title)}`))));
}

function outcome(a) {
  const set = (status, message) => send(`status-${a.id}`, 'PUT', `alerts/${a.id}/status`, { status }, message);
  const disabled = busy(`status-${a.id}`);
  if (a.status !== 'open') return button('Rouvrir l’alerte', { class: 'button quiet', disabled, onclick: () => set('open', 'Alerte rouverte.') });
  return [
    button('Tout est fait', { disabled, onclick: () => set('resolved', 'Bravo, cette alerte est traitée.') }, 'check'),
    button('Je ne suis pas concerné', { class: 'button quiet', disabled, onclick: () => set('ignored', 'Alerte écartée. Vous pourrez la rouvrir.') }),
  ];
}

function facts(a) {
  return h('dl', { class: 'facts-list' },
    h('div', null, h('dt', null, 'Gravité'), h('dd', null, badge(a.level, upper(LEVELS[a.level].label.replace('Gravité ', ''))))),
    a.date && h('div', null, h('dt', null, a.leaks > 1 ? 'Fuite la plus récente' : a.exact ? 'Date de la fuite' : 'Rendue publique'), h('dd', null, day(a.date))),
    h('div', null, h('dt', null, 'Données touchées'), h('dd', null, a.data.length ? h('ul', { class: 'tags' }, a.data.map((d) => h('li', { 'data-level': d.level }, mark(d.level), d.label))) : 'Encore inconnues')),
    a.records > 0 && h('div', null, h('dt', null, 'Ampleur'), h('dd', null, accounts(a.records))),
    a.email && h('div', null, h('dt', null, 'Votre adresse'), h('dd', null, mask(a.email))),
    h('div', null, h('dt', null, 'Fiabilité'), h('dd', null, upper(a.trustLabel))),
    h('div', null, h('dt', null, 'Repérée par VigiFuite'), h('dd', null, ago(a.detectedAt))));
}

function report(r) {
  const name = app.state.sources.find((s) => s.id === r.source)?.name ?? r.source;
  return h('article', { class: 'report', 'data-key': `${r.source}-${r.url ?? r.title}` },
    h('h3', { lang: r.lang === 'en' ? 'en' : null }, r.title),
    h('p', { class: 'small' }, [r.date ? `Fuite du ${day(r.date)}` : r.published && `Publié le ${day(r.published)}`, r.trustLabel].filter(Boolean).join(' · ')),
    r.exposure === 'found' && h('p', { class: 'small' }, h('strong', null, 'Votre adresse figure dans cette fuite.')),
    r.exposure === 'absent' && h('p', { class: 'small' }, 'Votre adresse ne figure pas dans cette fuite.'),
    r.sensitive && h('p', { class: 'small' }, 'Site sensible : la source n’indique pas si votre adresse y figure.'),
    r.summary && h('p', { lang: r.lang === 'en' ? 'en' : null }, r.summary),
    r.url ? out(r.url, `Lire sur ${name}`) : h('p', { class: 'small' }, `Source : ${name}`));
}
