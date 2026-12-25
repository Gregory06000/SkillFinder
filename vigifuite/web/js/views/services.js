// Liste des services, puis page d'un service avec ses liens d'action.

import { app, call } from '../api.js';
import { h } from '../dom.js';
import { day, fold, mask, plural } from '../text.js';
import { ACTIONS, badge, busy, button, confirm, field, icon, mark, out, provenance, render, run, send, status, target, title, unwatched } from '../ui.js';
import { alertRow } from './alerts.js';
import { addForm } from './add.js';
import { exportButton, exportPanel, importButton, importPanel } from './transfer.js';

let search = '';
let reveal = false; // adresses e-mail en clair

export function services() {
  const all = [...app.state.services].sort((a, b) => a.name.localeCompare(b.name, 'fr'));
  const wanted = fold(search.trim());
  const list = wanted ? all.filter((s) => fold(`${s.name} ${s.domain ?? ''} ${s.email ?? ''}`).includes(wanted)) : all;
  return h('div', { class: 'wrap page' },
    title('Vos services', h('div', { class: 'row' }, importButton('Importer'), all.length > 0 && exportButton())),
    importPanel(), exportPanel(), addForm(),
    all.length > 0 && h('div', { class: 'row between tools' },
      h('p', { role: 'status' }, wanted ? `${plural(list.length, 'résultat', 'résultats')}` : plural(all.length, 'service surveillé', 'services surveillés')),
      h('div', { class: 'row' },
        all.some((s) => s.email) && button(reveal ? 'Masquer les adresses' : 'Afficher les adresses', { class: 'button quiet', 'aria-pressed': String(reveal), onclick: () => { reveal = !reveal; render(); } }, 'eye'),
        all.length > 8 && h('input', { type: 'search', 'aria-label': 'Rechercher dans vos services', placeholder: 'Rechercher', oninput: (e) => { search = e.target.value; render(); } }))),
    h('ul', { class: 'services' }, list.map(row)),
    !all.length && h('p', { class: 'empty' }, 'Votre liste est vide. Ajoutez un premier service ci-dessus.'));
}

function row(s) {
  return h('li', { class: 'service', 'data-key': s.id },
    h('a', { class: 'service-name', href: `#/services/${s.id}` }, mark(unwatched(s) ? 'off' : s.level),
      h('span', null, h('strong', null, s.name), h('span', { class: 'small' }, [s.domain, s.email && (reveal ? s.email : mask(s.email))].filter(Boolean).join(' · ') || 'Site non précisé'))),
    h('span', { class: 'service-state' }, s.open ? `${status(s)}, ${plural(s.open, 'alerte', 'alertes')}` : status(s)),
    h('div', { class: 'service-links' }, Object.entries(ACTIONS).map(([id, a]) => {
      const link = target(s.links, id);
      // Seuls les liens directs figurent ici ; la page du service détaille les autres.
      return link?.direct && out(link.url, [icon(a.icon), h('span', null, a.short)], { class: 'chip', 'data-kind': id, title: `${a.label} (${s.name})` });
    })));
}

export function service(id) {
  const s = app.state.services.find((x) => x.id === id);
  if (!s) return h('div', { class: 'wrap page' }, title('Ce service n’est plus dans votre liste'), h('p', null, h('a', { href: '#/services' }, 'Revenir à vos services')));
  const alerts = app.state.alerts.filter((a) => a.serviceId === id).sort((a, b) => (a.status !== 'open') - (b.status !== 'open') || (b.date ?? '').localeCompare(a.date ?? ''));
  return h('div', { class: 'wrap page' },
    h('a', { class: 'back', href: '#/services' }, icon('back'), 'Vos services'),
    title(s.name, badge(unwatched(s) ? 'off' : s.level, status(s))),
    h('p', null, s.links.home ? out(s.links.home, s.domain ?? s.links.home.replace('https://', '')) : 'Site non précisé.', s.email && ` · ${s.email}`, !s.vague && ` · surveillé depuis le ${day(s.since)}`),
    !s.domain && h('p', { class: 'note' }, s.vague
      ? 'Ce nom est trop général pour être reconnu dans les fuites publiées : ce service n’est pas surveillé. Précisez son site ci-dessous.'
      : 'Ajoutez le site de ce service pour une surveillance plus sûre : sans lui, seul le nom est recherché.'),
    h('section', { class: 'block' },
      h('div', { class: 'head' }, h('h2', null, 'Agir sur ce compte'),
        button(busy(`links-${id}`) ? 'Vérification…' : 'Vérifier ces liens', { class: 'button quiet', disabled: busy(`links-${id}`), onclick: () => check(s) }, 'refresh')),
      h('ul', { class: 'actions' }, password(s), twofa(s), deletion(s))),
    alerts.length > 0 && h('section', { class: 'block' }, h('h2', null, 'Fuites connues'), h('ul', { class: 'alerts' }, alerts.map((a) => alertRow(a)))),
    h('section', { class: 'block' },
      h('h2', null, 'Modifier'),
      editForm(s),
      button('Retirer ce service', { class: 'button quiet danger-text', disabled: busy(`remove-${id}`), onclick: () => remove(s) }, 'trash')));
}

const check = (s) => run(`links-${s.id}`, () => call('POST', `services/${s.id}/links`), (res) => {
  const found = Object.values(res);
  const dead = found.filter((c) => c.status === 'dead').length;
  if (!found.length) return 'Aucun lien à vérifier pour ce service.';
  return dead ? `${plural(dead, 'lien ne répond plus', 'liens ne répondent plus')}.` : 'Vérification terminée.';
});

function action(id, s, text) {
  const link = target(s.links, id);
  const source = link?.direct || s.links[id].check?.status === 'dead' ? provenance(s.links[id]) : id !== 'twofa' && 'Page directe non recensée : cherchez « Sécurité » ou « Mon compte » sur le site.';
  return h('li', { class: 'action' }, icon(ACTIONS[id].icon),
    h('div', null, h('h3', null, ACTIONS[id].label), h('p', null, text),
      source && h('p', { class: 'small' }, source)),
    link && out(link.url, link.direct ? 'Ouvrir la page' : 'Ouvrir le site', { class: link.direct ? 'button' : 'button quiet' }));
}

const password = (s) => action('password', s, 'Choisissez un mot de passe long, que vous n’utilisez nulle part ailleurs.');

function twofa(s) {
  const { methods, listed } = s.links.twofa;
  if (listed) return action('twofa', s, `Disponible : ${methods.join(', ')}.`);
  return action('twofa', s, target(s.links, 'twofa')?.direct
    ? 'Un code demandé en plus du mot de passe bloque un pirate qui connaît ce dernier.'
    : 'Les bases publiques n’en recensent pas pour ce service. Il en propose peut-être une malgré tout : regardez dans les paramètres de votre compte.');
}

function deletion(s) {
  const { difficulty, note, noteLang, noteSource, email } = s.links.deletion;
  return action('deletion', s, [
    difficulty === 'impossible' ? 'Ce service ne permet pas de supprimer son compte.'
      : difficulty === 'difficile' && !note ? 'Suppression difficile : il faut contacter le service client.'
        : difficulty ? `Suppression ${difficulty}.` : 'Un compte dont vous ne vous servez plus peut fuiter un jour : mieux vaut le supprimer.',
    note && [noteSource === 'jdm' ? ' JustDeleteMe précise : ' : ' ', h('span', { lang: noteLang || 'fr' }, note)],
    email && [' Demande par e-mail : ', h('a', { href: `mailto:${email}` }, email), '.'],
  ]);
}

function editForm(s) {
  const custom = s.custom ?? {};
  return h('form', { class: 'edit', 'data-key': `edit-${s.id}`, onsubmit: (e) => {
    e.preventDefault();
    const f = e.target;
    run('edit', () => call('PUT', `services/${s.id}`, {
      name: f.elements['edit-nom'].value, domain: f.elements['edit-site'].value, email: f.elements['edit-email'].value,
      links: { password: f.elements['lien-password'].value, twofa: f.elements['lien-twofa'].value, deletion: f.elements['lien-deletion'].value },
    }), 'Modifications enregistrées.');
  } },
  h('div', { class: 'grid' },
    field({ id: 'edit-nom', label: 'Nom', value: s.name, maxlength: 80, required: true }),
    field({ id: 'edit-site', label: 'Site', value: s.domain ?? '', placeholder: 'exemple.fr' }),
    field({ id: 'edit-email', label: 'Adresse e-mail (facultatif)', type: 'email', value: s.email ?? '' })),
  h('details', null, h('summary', null, 'Corriger les liens d’action'),
    h('p', { class: 'help' }, 'Laissez vide pour garder les liens proposés par VigiFuite.'),
    Object.entries(ACTIONS).map(([id, a]) => field({ id: `lien-${id}`, label: a.label, type: 'url', value: custom[id] ?? '', placeholder: s.links[id].url ?? 'https://' }))),
  button('Enregistrer', { type: 'submit', disabled: busy('edit') }));
}

async function remove(s) {
  if (!await confirm({ title: `Retirer ${s.name} ?`, text: 'Ce service ne sera plus surveillé et ses alertes seront effacées. Votre compte sur le site n’est pas modifié.', action: 'Retirer', danger: true })) return;
  if (await send(`remove-${s.id}`, 'DELETE', `services/${s.id}`, undefined, `${s.name} n’est plus surveillé.`)) location.hash = '#/services';
}

