// Éléments communs à tous les écrans.

import { app, call, refresh } from './api.js';
import { h, patch } from './dom.js';
import { icon, mark } from './icons.js';
import { ago, host } from './text.js';

export { icon, mark };

/** Niveaux de gravité, sur l'échelle de la vigilance météo. */
export const LEVELS = [
  { color: 'verte', label: 'Aucune alerte' },
  { color: 'jaune', label: 'Gravité modérée' },
  { color: 'orange', label: 'Gravité élevée' },
  { color: 'rouge', label: 'Gravité critique' },
];

let draw = () => {};
/** Indique la fonction qui redessine la page. */
export const onRender = (fn) => { draw = fn; };
export const render = () => draw();

const pending = new Set();
export const busy = (key) => pending.has(key);

/**
 * Exécute une action : bouton désactivé pendant ce temps, données relues, message
 * affiché. Renvoie true si l'action a réussi.
 */
export async function run(key, task, success) {
  if (pending.has(key)) return false;
  pending.add(key);
  toasts = toasts.filter((t) => t.key !== key); // l'échec précédent n'a plus d'intérêt
  drawToasts();
  render();
  try {
    const result = await task();
    await refresh();
    const message = typeof success === 'function' ? success(result) : success;
    if (message) toast(message);
    return true;
  } catch (error) {
    toast(error.message, true, key);
    return false;
  } finally {
    pending.delete(key);
    render();
  }
}

export const send = (key, method, path, body, success) => run(key, () => call(method, path, body), success);

// --- Messages passagers ---

let toasts = [];

export function toast(text, error = false, key = '') {
  const item = { id: Math.random().toString(36).slice(2), text, error, key };
  toasts = [...toasts.slice(-2), item];
  drawToasts();
  setTimeout(() => dismiss(item), error ? 12000 : 6000);
}

function dismiss(item) {
  toasts = toasts.filter((t) => t !== item);
  drawToasts();
}

function drawToasts() {
  patch(document.getElementById('messages'), toasts.map((t) => h('div', { class: t.error ? 'toast error' : 'toast', 'data-key': t.id },
    icon(t.error ? 'alert' : 'check'), h('p', null, t.text),
    h('button', { type: 'button', class: 'plain', onclick: () => dismiss(t), 'aria-label': 'Fermer ce message' }, icon('close')))));
}

// --- Fenêtres ---

/** Demande une confirmation. Renvoie une promesse de booléen. */
export function confirm({ title, text, action, danger }) {
  return new Promise((resolve) => {
    const close = (answer) => { dialog.close(); dialog.remove(); resolve(answer); };
    const dialog = h('dialog', { 'aria-labelledby': 'question' },
      h('h2', { id: 'question' }, title), h('p', null, text),
      h('div', { class: 'row end' },
        h('button', { type: 'button', class: 'button quiet', onclick: () => close(false) }, 'Annuler'),
        h('button', { type: 'button', class: danger ? 'button danger' : 'button', onclick: () => close(true) }, action)));
    dialog.addEventListener('cancel', (e) => { e.preventDefault(); close(false); });
    document.body.append(dialog);
    dialog.showModal();
  });
}

// --- Éléments ---

/** Lien vers un site extérieur, ouvert dans un nouvel onglet. */
export function out(href, label, props) {
  return h('a', { href, target: '_blank', rel: 'noopener noreferrer', ...props }, label, icon('external'), h('span', { class: 'sr' }, ' (nouvel onglet)'));
}

export function button(label, props, name) {
  const drawing = name && icon(name);
  const text = h('span', null, label);
  return h('button', { type: 'button', class: 'button', ...props }, name === 'next' ? [text, drawing] : [drawing, text]);
}

export function badge(level, label = LEVELS[level].label) {
  return h('span', { class: 'badge', 'data-level': level }, mark(level), label);
}

export function title(text, ...after) {
  return h('header', { class: 'head' }, h('h1', { tabindex: '-1' }, text), after);
}

/** Interrupteur accompagné d'un texte. */
export function toggle({ id, label, help, checked, disabled, onchange }) {
  return h('div', { class: 'toggle' },
    h('input', { type: 'checkbox', role: 'switch', id, checked, disabled, onchange: (e) => onchange(e.target.checked), 'aria-describedby': help ? `${id}-aide` : null }),
    h('div', null, h('label', { for: id }, label), help && h('p', { id: `${id}-aide`, class: 'help' }, help)));
}

/** Champ de formulaire avec son libellé. */
export function field({ id, label, help, ...props }) {
  return h('div', { class: 'field' },
    h('label', { for: id }, label),
    h('input', { id, name: id, autocomplete: 'off', 'aria-describedby': help ? `${id}-aide` : null, ...props }),
    help && h('p', { id: `${id}-aide`, class: 'help' }, help));
}

/**
 * Lien vers la page d'où vient un signalement. XposedOrNot n'a pas de page par
 * fuite : il renvoie vers un article d'un autre site ou, à défaut, vers son accueil.
 */
export function origin(report, verb = 'Lire sur ') {
  const source = app.state.sources.find((s) => s.id === report.source);
  const name = source?.name ?? report.source;
  if (!report.url) return h('p', { class: 'small' }, `Source : ${name}`);
  if (report.url === source?.site) return out(report.url, `Source : ${name}`);
  const elsewhere = source && host(report.url) !== host(source.site);
  return h('p', null, out(report.url, verb + (elsewhere ? host(report.url) : name)), elsewhere && h('span', { class: 'small' }, ` · signalé par ${name}`));
}

/** Résumé d'une source. Une liste de données y tient une ligne par élément. */
export const excerpt = (text) => text.split('\n').join(' · ');

// --- Liens d'action ---

export const ACTIONS = {
  password: { icon: 'key', label: 'Changer le mot de passe', short: 'Mot de passe' },
  twofa: { icon: 'shield', label: 'Activer la double authentification', short: 'Double authentification' },
  deletion: { icon: 'trash', label: 'Supprimer le compte', short: 'Suppression' },
};

/** Lien à proposer pour une action : la page directe ou, à défaut, l'accueil du site. */
export function target(links, action) {
  const link = links[action];
  if (link?.url && link.check?.status !== 'dead') return { url: link.url, direct: true };
  return links.home ? { url: links.home, direct: false } : null;
}

/** Explique d'où vient un lien et s'il a été vérifié. */
export function provenance(link) {
  const parts = [];
  if (link.source === 'user') parts.push('Lien que vous avez choisi');
  else if (link.source === 'standard') parts.push('Adresse standard trouvée sur le site');
  else if (link.source === 'fr') parts.push('Lien relevé par VigiFuite sur le site officiel');
  else if (link.source) parts.push(`Lien fourni par ${app.state.about.origins.find((o) => o.id === link.source)?.name ?? link.source}`);
  const { status, at } = link.check ?? {};
  if (status === 'ok') parts.push(`vérifié ${ago(at)}`);
  if (status === 'unsure') parts.push('vérification impossible : le site n’a pas répondu ou refuse les robots');
  if (status === 'dead') parts.push('page introuvable lors de la dernière vérification');
  return parts.length ? `${parts.join(', ')}.` : '';
}

/** Service sans site et au nom trop général : aucune fuite ne pourrait lui être rattachée. */
export const unwatched = (service) => Boolean(service.vague && !service.open);

/** État d'un service en quelques mots. */
export const status = (service) => (service.open ? LEVELS[service.level].label : unwatched(service) ? 'Site à préciser' : 'Aucune alerte');

/** Message affiché après l'ajout d'un service. */
export const added = (name, vague) => (vague ? `« ${name} » est un nom trop général pour être surveillé. Ouvrez sa fiche pour préciser son site.` : `${name} est maintenant surveillé.`);

/** Alertes à traiter, de la plus urgente à la moins urgente. */
export function openAlerts() {
  return app.state.alerts.filter((a) => a.status === 'open')
    .sort((a, b) => a.past - b.past || b.level - a.level || (b.date ?? '').localeCompare(a.date ?? ''));
}

export const required = (alert) => alert.steps.filter((s) => !s.optional);
export const nextStep = (alert) => required(alert).find((s) => !s.doneAt);
