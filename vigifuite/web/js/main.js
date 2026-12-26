// Point d'entrée : choisit l'écran à afficher et garde les données à jour.

import { app, refresh } from './api.js';
import { announce } from './browser.js';
import { h, patch } from './dom.js';
import { plural } from './text.js';
import { mark, onRender, openAlerts, title } from './ui.js';
import { alert, alerts } from './views/alerts.js';
import { guidePage, guides } from './views/guides.js';
import { home } from './views/home.js';
import { login } from './views/login.js';
import { news } from './views/news.js';
import { password } from './views/password.js';
import { service, services } from './views/services.js';
import { settings } from './views/settings.js';

const ROUTES = [
  [/^$/, home, 'Tableau de bord'],
  [/^services$/, services, 'Vos services'],
  [/^services\/(\w+)$/, service, 'Service'],
  [/^alertes$/, () => alerts('open'), 'Alertes'],
  [/^alertes\/traitees$/, () => alerts('resolved'), 'Alertes traitées'],
  [/^alertes\/ecartees$/, () => alerts('ignored'), 'Alertes écartées'],
  [/^alertes\/(\w+)$/, alert, 'Alerte'],
  [/^actualite$/, news, 'Fuites récentes'],
  [/^fiches$/, guides, 'Fiches pratiques'],
  [/^fiches\/([\w-]+)$/, guidePage, 'Fiche pratique'],
  [/^mot-de-passe$/, password, 'Tester un mot de passe'],
  [/^reglages$/, settings, 'Réglages'],
];

const MENU = [['', 'Tableau de bord'], ['services', 'Services'], ['alertes', 'Alertes'], ['actualite', 'Fuites récentes'], ['fiches', 'Fiches'], ['reglages', 'Réglages']];

const path = () => location.hash.replace(/^#\/?/, '').replace(/\/$/, '');

function screen() {
  if (app.stopped) return h('div', { class: 'wrap page reading' }, title('VigiFuite est arrêté'), h('p', null, 'Vos services ne sont plus surveillés. Relancez l’application quand vous le souhaitez, et fermez cet onglet.'));
  if (app.locked) return login();
  if (!app.state) return h('div', { class: 'wrap page' }, h('p', { role: 'status' }, app.offline ? 'VigiFuite ne répond pas. Vérifiez que l’application est lancée.' : 'Chargement…'));
  for (const [pattern, view] of ROUTES) {
    const m = pattern.exec(path());
    if (m) return view(...m.slice(1));
  }
  return h('div', { class: 'wrap page' }, title('Page introuvable'), h('p', null, h('a', { href: '#/' }, 'Revenir au tableau de bord')));
}

function menu() {
  if (!app.state || app.locked || app.stopped) return null;
  const open = openAlerts();
  const current = path().split('/')[0];
  return MENU.map(([id, label]) => h('a', { href: `#/${id}`, 'aria-current': current === id ? 'page' : null }, label,
    id === 'alertes' && open.length > 0 && h('span', { class: 'count', 'data-level': Math.max(...open.map((a) => a.level)), 'aria-label': `, ${plural(open.length, 'alerte à traiter', 'alertes à traiter')}` }, String(open.length))));
}

function draw() {
  patch(document.getElementById('menu'), menu());
  patch(document.getElementById('avis'), app.offline && app.state && !app.stopped && h('p', { class: 'wrap' }, mark('off'),
    `VigiFuite ne répond plus : ces informations ne sont plus à jour. ${app.state.phone.here ? 'Vérifiez que l’ordinateur est allumé et que ce téléphone est connecté à la même box.' : 'Relancez l’application.'}`));
  patch(document.getElementById('contenu'), screen());
  const name = app.stopped ? 'Arrêté' : app.locked ? 'Connexion' : ROUTES.find(([pattern]) => pattern.test(path()))?.[2] ?? 'Page introuvable';
  const open = app.state && !app.locked ? openAlerts().length : 0;
  document.title = `${open ? `(${open}) ` : ''}${name} · VigiFuite`;
}

let timer;

/** Relit l'état : souvent pendant une vérification, rarement le reste du temps. */
async function loop() {
  clearTimeout(timer);
  if (!app.stopped) {
    await refresh();
    if (app.state && !app.locked) announce();
    draw(); // même sans changement, pour les durées (« il y a 3 min »)
  }
  timer = setTimeout(loop, app.offline || app.state?.monitor.running || app.state?.monitor.last === undefined ? 2000 : 15000);
}

onRender(draw);

window.addEventListener('hashchange', () => {
  // Une nouvelle page repart de zéro : rien ne doit rester de la précédente.
  document.getElementById('contenu').replaceChildren();
  draw();
  window.scrollTo(0, 0);
  document.querySelector('#contenu h1')?.focus({ preventScroll: true });
});
document.querySelector('.skip').onclick = (e) => {
  e.preventDefault(); // l'adresse sert déjà à choisir l'écran
  document.querySelector('#contenu h1')?.focus();
};
document.addEventListener('visibilitychange', () => { if (!document.hidden) loop(); });

loop();
