// Tableau de bord : le bulletin de vigilance, les prochaines étapes et l'état de
// chaque service.

import { app } from '../api.js';
import { h } from '../dom.js';
import { GUIDES } from '../guides.js';
import { accounts, ago, lower, month, plural, sentence, span, until } from '../text.js';
import { LEVELS, busy, button, icon, mark, nextStep, openAlerts, out, required, send, status, target, unwatched } from '../ui.js';
import { welcome } from './welcome.js';

const DAY = 24 * 3600e3;

export function home() {
  const { services, settings } = app.state;
  if (!services.length || !settings.welcomed) return welcome();
  const alerts = openAlerts();
  return [bulletin(alerts), figures(alerts), todo(alerts), board(), help()];
}

/** Résume la situation. Un doute sur la surveillance n'est jamais présenté comme rassurant. */
export function situation(state, alerts, now = Date.now()) {
  const active = state.sources.filter((s) => s.enabled);
  const last = Math.max(0, ...active.map((s) => Date.parse(s.checkedAt) || 0));
  if (alerts.length) {
    const level = Math.max(...alerts.map((a) => a.level));
    const recent = alerts.filter((a) => !a.past);
    const first = alerts[0];
    if (recent.length) {
      return {
        level, first, title: `Vigilance ${LEVELS[level].color}`,
        text: (recent.length === 1 ? `Fuite de données chez ${first.subject}${what(first)}.` : `${recent.length} fuites récentes touchent vos services : ${sentence(names(recent))}.`)
          + (recent.length < alerts.length ? ` ${plural(alerts.length - recent.length, 'fuite passée reste à vérifier', 'fuites passées restent à vérifier')}.` : ''),
      };
    }
    return {
      level, first, title: alerts.length === 1 ? 'Une fuite passée à vérifier' : `${plural(alerts.length, 'fuite passée', 'fuites passées')} à vérifier`,
      text: `${sentence(names(alerts))} ${alerts.length === 1 ? 'a' : 'ont'} déjà subi une fuite. Quelques étapes suffisent pour vous en protéger.`,
    };
  }
  if (!active.length) return { level: 'off', title: 'Surveillance désactivée', text: 'Toutes les sources sont désactivées dans les réglages : aucune fuite ne peut être détectée.', link: ['Choisir les sources', '#/reglages'] };
  if (!last && !active.some((s) => s.error)) return { level: 'off', title: 'Première vérification en cours', text: 'VigiFuite télécharge les listes de fuites connues. Cela prend moins d’une minute.' };
  if (now - last > DAY) return { level: 'off', title: 'Aucune nouvelle des sources', text: `${last ? `Dernière réponse ${ago(last)}` : 'Aucune source n’a encore répondu'}. Vérifiez votre connexion Internet.`, link: ['Voir le détail', '#/reglages'] };
  return { level: 0, title: 'Rien à signaler', text: 'Aucune fuite connue ne réclame votre attention.' };
}

const names = (alerts) => {
  const list = alerts.slice(0, 3).map((a) => a.subject);
  return alerts.length > 3 ? [...list, plural(alerts.length - 3, 'autre', 'autres')] : list;
};

function what(alert) {
  const data = alert.data.slice(0, 4).map((d) => lower(d.label));
  return data.length ? ` : ${sentence(alert.data.length > 4 ? [...data, 'd’autres données'] : data)}` : '';
}

function bulletin(alerts) {
  const { monitor } = app.state;
  const s = situation(app.state, alerts);
  return h('section', { class: 'bulletin', 'data-level': s.level, 'aria-labelledby': 'bulletin' },
    h('div', { class: 'wrap' },
      h('div', { class: 'bulletin-text' },
        h('h1', { id: 'bulletin', tabindex: '-1' }, s.title),
        h('p', { class: 'lead' }, s.text),
        h('div', { class: 'row' },
          s.first && h('a', { class: 'button strong', href: `#/alertes/${s.first.id}` }, alerts.length > 1 ? `Commencer par ${s.first.subject}` : 'Voir quoi faire', icon('next')),
          s.link && h('a', { class: 'button strong', href: s.link[1] }, s.link[0]),
          button(monitor.running || busy('check') ? 'Vérification en cours…' : 'Vérifier maintenant',
            { class: 'button ghost', disabled: monitor.running || busy('check'), onclick: () => send('check', 'POST', 'check') }, 'refresh')),
        h('p', { class: 'small' },
          monitor.last ? `Dernière vérification ${ago(monitor.last)}. ` : '',
          monitor.paused
            ? ['Surveillance en pause. ', h('button', { type: 'button', class: 'link', onclick: () => send('pause', 'PATCH', 'settings', { paused: false }) }, 'Reprendre')]
            : monitor.next && !monitor.running ? `Prochaine ${until(monitor.next)}.` : ''),
        missed()),
      h('div', { class: 'bulletin-mark' }, mark(s.level))));
}

/** Un observatoire n'a pas pu être suivi assez longtemps pour que des fuites aient échappé à VigiFuite. */
function missed() {
  const source = app.state.sources.find((s) => s.enabled && s.missed && s.kind === 'tracker');
  return source && h('p', { class: 'small' }, `VigiFuite n’a pas pu suivre ${source.name} ${span(source.missed.from, source.missed.to)}. `,
    out(source.site, 'Parcourir ses dernières fuites'));
}

function figures(alerts) {
  const services = app.state.services.filter((s) => s.open || !s.vague); // les autres ne sont pas surveillés
  const counts = [0, 1, 2, 3].map((l) => services.filter((s) => (s.open ? Math.max(s.level, 1) : 0) === l).length);
  // Les étapes des alertes écartées ne comptent pas : personne n'a à les faire.
  const followed = app.state.alerts.filter((a) => a.status !== 'ignored').flatMap(required);
  const done = followed.filter((s) => s.doneAt).length;
  return h('section', { class: 'figures wrap', 'aria-label': 'Vue d’ensemble' },
    figure(counts[0], counts[0] >= 2 ? 'services sans alerte' : 'service sans alerte', `sur ${plural(services.length, 'service surveillé', 'services surveillés')}`,
      h('div', { class: 'split' }, counts.map((n, level) => n > 0 && h('span', { 'data-level': level, style: { 'flex-grow': n }, title: `${LEVELS[level].label} : ${plural(n, 'service', 'services')}` })))),
    figure(alerts.length, alerts.length >= 2 ? 'alertes à traiter' : 'alerte à traiter', legend(alerts)),
    figure(followed.length - done, followed.length - done >= 2 ? 'étapes à faire' : 'étape à faire', !followed.length ? 'Rien à faire pour l’instant' : done ? `${done} sur ${plural(followed.length, 'déjà faite', 'déjà faites')}` : 'Aucune faite pour l’instant',
      followed.length > 0 && h('div', { class: 'meter', role: 'img', 'aria-label': `${done} étapes faites sur ${followed.length}` }, h('span', { style: { width: `${(100 * done) / followed.length}%` } }))));
}

function figure(value, label, detail, extra) {
  return h('div', { class: 'figure' }, h('p', { class: 'value' }, value), h('div', null, h('p', { class: 'label' }, label), h('p', { class: 'small' }, detail), extra));
}

function legend(alerts) {
  const parts = [3, 2, 1].map((l) => [alerts.filter((a) => a.level === l).length, ['', 'modérée', 'élevée', 'critique'][l]])
    .filter(([n]) => n).map(([n, name]) => `${n} ${name}${n > 1 ? 's' : ''}`);
  return parts.length ? `Gravité : ${sentence(parts)}` : 'Aucune pour l’instant';
}

const SHOWN = 5;

/** Une seule étape par alerte : la prochaine à faire. */
function todo(alerts) {
  if (!alerts.length) return null;
  return h('section', { class: 'wrap block', 'aria-labelledby': 'afaire' },
    h('div', { class: 'head' }, h('h2', { id: 'afaire' }, 'À faire maintenant'),
      alerts.length > SHOWN && h('a', { href: '#/alertes' }, `Voir les ${alerts.length} alertes`)),
    h('ul', { class: 'tasks' }, alerts.slice(0, SHOWN).map(task)));
}

function task(alert) {
  const step = nextStep(alert);
  const steps = required(alert);
  const link = step?.action && target(alert.links, step.action);
  const key = `step-${alert.id}`;
  return h('li', { class: 'task', 'data-key': alert.id, 'data-level': alert.level },
    mark(alert.level),
    h('div', { class: 'task-text' },
      h('p', { class: 'small' }, h('a', { href: `#/alertes/${alert.id}` }, alert.subject), ` · ${alert.past ? 'fuite passée' : 'fuite récente'}`,
        alert.date && ` (${month(alert.date)})`, alert.records > 0 && ` · ${accounts(alert.records)}`),
      h('h3', null, step ? step.title : 'Tout est fait'),
      step && h('p', null, step.detail),
      step && h('p', { class: 'small' }, `Étape ${steps.indexOf(step) + 1} sur ${steps.length}`)),
    h('div', { class: 'task-actions' },
      link && out(link.url, link.direct ? 'Ouvrir la page' : 'Ouvrir le site', { class: 'button' }),
      step && !link && step.guide && h('a', { class: 'button', href: `#/fiches/${step.guide}` }, 'Lire la fiche'),
      step && button(busy(key) ? '…' : step.id === 'password' && alert.past ? 'Déjà changé' : 'C’est fait',
        { class: 'button quiet', disabled: busy(key), onclick: () => send(key, 'PUT', `alerts/${alert.id}/steps/${step.id}`, { done: true }) }, 'check')));
}

function board() {
  const services = [...app.state.services].sort((a, b) => b.level - a.level || a.name.localeCompare(b.name, 'fr'));
  return h('section', { class: 'band' }, h('div', { class: 'wrap' },
    h('div', { class: 'head' }, h('h2', null, 'Vos services'), h('a', { href: '#/services' }, 'Gérer la liste')),
    h('ul', { class: 'cells' },
      services.map((s) => h('li', { 'data-key': s.id }, h('a', { class: 'cell', href: `#/services/${s.id}`, 'data-level': s.level },
        mark(unwatched(s) ? 'off' : s.level), h('strong', null, s.name), h('span', null, status(s))))),
      h('li', { 'data-key': 'plus' }, h('a', { class: 'cell more', href: '#/services' }, icon('plus'), h('strong', null, 'Ajouter un service'))))));
}

function help() {
  return h('section', { class: 'wrap block', 'aria-labelledby': 'reflexes' },
    h('div', { class: 'head' }, h('h2', { id: 'reflexes' }, 'Les bons réflexes'), h('a', { href: '#/fiches' }, 'Toutes les fiches')),
    h('ul', { class: 'guides' }, ['fuite', 'compte-pirate', 'hameconnage', 'mots-de-passe'].map((id) => GUIDES.find((g) => g.id === id)).map((g) =>
      h('li', null, h('a', { class: 'guide', href: `#/fiches/${g.id}` }, icon(g.icon), h('strong', null, g.title), h('span', null, g.summary))))));
}

