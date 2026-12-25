// Mini-fiches pratiques.

import { h } from '../dom.js';
import { GUIDES, guide } from '../guides.js';
import { icon, out, title } from '../ui.js';

export function guides() {
  return h('div', { class: 'wrap page' },
    title('Fiches pratiques'),
    h('p', null, 'Que faire en cas de cyberattaque ? Des gestes simples, dans le bon ordre.'),
    h('ul', { class: 'guides' }, GUIDES.map((g) => h('li', null,
      h('a', { class: 'guide', href: `#/fiches/${g.id}` }, icon(g.icon), h('strong', null, g.title), h('span', null, g.summary))))),
    tool(),
    h('p', { class: 'note' }, 'Besoin d’aide tout de suite ? ', out('https://17cyber.gouv.fr', '17Cyber'), ' vous conseille gratuitement, 24 h/24, et vous met en relation avec un policier ou un gendarme si c’est nécessaire.'));
}

const tool = () => h('p', null, h('a', { class: 'button quiet', href: '#/mot-de-passe' }, icon('key'), 'Tester un mot de passe'));

export function guidePage(id) {
  const g = guide(id);
  if (!g) return h('div', { class: 'wrap page' }, title('Cette fiche n’existe pas'), h('p', null, h('a', { href: '#/fiches' }, 'Voir toutes les fiches')));
  return h('div', { class: 'wrap page reading' },
    h('a', { class: 'back', href: '#/fiches' }, icon('back'), 'Fiches pratiques'),
    title(g.title),
    h('p', { class: 'lead' }, g.summary),
    h('ol', { class: 'advice' }, g.steps.map(([head, text]) => h('li', null, h('h2', null, head), h('p', null, text)))),
    g.tool && tool(),
    g.links.length > 0 && h('section', { class: 'panel' }, h('h2', null, 'Pour aller plus loin'),
      h('ul', { class: 'links' }, g.links.map((l) => h('li', null, l.url.startsWith('tel:') ? h('a', { href: l.url }, icon('phone'), l.label) : out(l.url, l.label))))));
}
