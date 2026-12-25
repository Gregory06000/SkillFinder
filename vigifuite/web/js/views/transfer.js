// Import et export de la liste de services.

import { app, call } from '../api.js';
import { h } from '../dom.js';
import { decode, parse } from '../import.js';
import { mask, plural } from '../text.js';
import { busy, button, icon, render, run, toast, toggle } from '../ui.js';

const MAX_SIZE = 20 << 20;

let draft = null;    // liste lue dans un fichier, à confirmer
let rejected = [];   // lignes refusées lors du dernier import
let exporting = false;
let withEmails = false;

export function importButton(label, props) {
  return h('label', { class: 'button quiet', ...props }, icon('upload'), label,
    h('input', { type: 'file', class: 'sr', accept: '.json,.csv,.txt,application/json,text/csv,text/plain', onchange: load }));
}

async function load(e) {
  const file = e.target.files[0];
  e.target.value = ''; // permet de choisir de nouveau le même fichier
  if (!file) return;
  try {
    if (file.size > MAX_SIZE) throw new Error('Ce fichier est trop volumineux.');
    const { services, skipped } = parse(decode(await file.arrayBuffer()));
    draft = { name: file.name, skipped, emails: true, items: services.map((s) => ({ ...s, keep: true })) };
    rejected = [];
  } catch (error) {
    draft = null;
    toast(error.message, true);
  }
  render();
  document.getElementById('import')?.scrollIntoView({ block: 'nearest' });
}

/** Aperçu à confirmer avant l'import. */
export function importPanel() {
  if (!draft) return rejected.length > 0 && refusals();
  const kept = draft.items.filter((s) => s.keep);
  const emails = draft.items.some((s) => s.email);
  return h('section', { class: 'panel', id: 'import', 'aria-labelledby': 'import-titre' },
    h('h2', { id: 'import-titre' }, `${plural(draft.items.length, 'service trouvé', 'services trouvés')} dans ${draft.name}`),
    h('p', null, 'Décochez ceux que vous ne voulez pas surveiller. Les mots de passe présents dans le fichier n’ont pas été lus.',
      draft.skipped > 0 && ` ${plural(draft.skipped, 'ligne ignorée', 'lignes ignorées')} (appareil local ou ligne vide).`),
    emails && toggle({ id: 'import-emails', label: 'Importer aussi les adresses e-mail', help: 'Elles seront chiffrées et resteront sur cet appareil.', checked: draft.emails, onchange: (v) => { draft.emails = v; render(); } }),
    h('ul', { class: 'choices' }, draft.items.map((s, i) => h('li', null, h('label', null,
      h('input', { type: 'checkbox', checked: s.keep, onchange: (e) => { s.keep = e.target.checked; render(); }, 'data-i': i }),
      h('span', null, h('strong', null, s.name || s.domain), h('span', { class: 'small' }, [s.name && s.domain, draft.emails && s.email && mask(s.email)].filter(Boolean).join(' · '))))))),
    h('div', { class: 'row' },
      button(`Importer ${plural(kept.length, 'service', 'services')}`, { disabled: !kept.length || busy('import'), onclick: confirmImport }),
      button('Annuler', { class: 'button quiet', onclick: () => { draft = null; render(); } })));
}

async function confirmImport() {
  const services = draft.items.filter((s) => s.keep).map(({ name, domain, email, links }) => ({ name, domain, links, email: draft.emails ? email : '' }));
  await run('import', async () => {
    const res = await call('POST', 'import', { services });
    draft = null;
    rejected = res.rejected;
    return res;
  }, (res) => `${[
    plural(res.added, 'service ajouté', 'services ajoutés'),
    res.completed && plural(res.completed, 'complété par votre adresse e-mail', 'complétés par votre adresse e-mail'),
    res.duplicates && plural(res.duplicates, 'déjà présent', 'déjà présents'),
  ].filter(Boolean).join(', ')}.`);
}

function refusals() {
  return h('section', { class: 'panel', role: 'status' },
    h('h2', null, `${plural(rejected.length, 'ligne n’a pas pu être importée', 'lignes n’ont pas pu être importées')}`),
    h('ul', null, rejected.slice(0, 20).map((r) => h('li', null, h('strong', null, r.name || 'Sans nom'), ` : ${r.reason}.`))),
    button('Fermer', { class: 'button quiet', onclick: () => { rejected = []; render(); } }));
}

export function exportButton() {
  return button('Exporter', { class: 'button quiet', 'aria-expanded': String(exporting), onclick: () => { exporting = !exporting; render(); } }, 'download');
}

/** Choix du format. Sans adresses e-mail par défaut, pour un partage sans risque. */
export function exportPanel() {
  if (!exporting) return null;
  const emails = app.state.services.some((s) => s.email);
  const link = (format, label) => h('a', { class: 'button', href: `/api/export?format=${format}${withEmails ? '&emails=1' : ''}`, download: '' }, label);
  return h('section', { class: 'panel', 'aria-labelledby': 'export-titre' },
    h('h2', { id: 'export-titre' }, 'Exporter la liste'),
    h('p', null, 'Pour la sauvegarder, la copier sur un autre appareil ou la partager avec un proche.'),
    emails && toggle({
      id: 'export-emails', label: 'Inclure mes adresses e-mail', checked: withEmails, onchange: (v) => { withEmails = v; render(); },
      help: 'Le fichier exporté n’est pas chiffré : ne l’envoyez à personne si vous cochez cette case.',
    }),
    h('div', { class: 'row' }, link('json', 'Fichier VigiFuite (JSON)'), link('csv', 'Tableur (CSV)'),
      button('Fermer', { class: 'button quiet', onclick: () => { exporting = false; render(); } })));
}
