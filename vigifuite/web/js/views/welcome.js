// Premier lancement : choisir ses services en quelques clics.

import { app, call } from '../api.js';
import { h } from '../dom.js';
import { plural } from '../text.js';
import { busy, button, icon, run, send } from '../ui.js';
import { addForm } from './add.js';
import { importButton, importPanel } from './transfer.js';

const POPULAR = [
  ['Google', 'google.com'], ['Facebook', 'facebook.com'], ['Instagram', 'instagram.com'], ['WhatsApp', 'whatsapp.com'],
  ['TikTok', 'tiktok.com'], ['Snapchat', 'snapchat.com'], ['Microsoft', 'microsoft.com'], ['Apple', 'apple.com'],
  ['Amazon', 'amazon.fr'], ['Leboncoin', 'leboncoin.fr'], ['Vinted', 'vinted.fr'], ['PayPal', 'paypal.com'],
  ['Cdiscount', 'cdiscount.com'], ['Fnac', 'fnac.com'], ['Carrefour', 'carrefour.fr'], ['E.Leclerc', 'e.leclerc'],
  ['Decathlon', 'decathlon.fr'], ['Booking.com', 'booking.com'], ['SNCF Connect', 'sncf-connect.com'], ['Doctolib', 'doctolib.fr'],
  ['Netflix', 'netflix.com'], ['Spotify', 'spotify.com'], ['Free', 'free.fr'], ['Orange', 'orange.fr'],
  ['SFR', 'sfr.fr'], ['Bouygues Telecom', 'bouyguestelecom.fr'], ['La Poste', 'laposte.fr'], ['Ameli', 'ameli.fr'],
  ['Impôts', 'impots.gouv.fr'], ['CAF', 'caf.fr'], ['France Travail', 'francetravail.fr'], ['LinkedIn', 'linkedin.com'],
];

export function welcome() {
  const { services } = app.state;
  const popular = new Set(POPULAR.map(([, domain]) => domain));
  const others = services.filter((s) => !popular.has(s.domain));
  return [
    h('section', { class: 'bulletin', 'data-level': 'off' }, h('div', { class: 'wrap' }, h('div', { class: 'bulletin-text' },
      h('h1', { tabindex: '-1' }, 'Soyez prévenu quand un site que vous utilisez se fait pirater'),
      h('p', { class: 'lead' }, 'Choisissez vos services. VigiFuite surveille les fuites de données à votre place et vous guide pas à pas si l’un d’eux est touché.')))),
    h('section', { class: 'wrap block' },
      h('h2', null, 'Lesquels utilisez-vous ?'),
      h('ul', { class: 'picks' }, POPULAR.map(([name, domain]) => pick(name, domain, services)),
        others.map((s) => pick(s.name, s.domain, services, s))),
      h('div', { class: 'narrow' }, h('h3', null, 'Un autre service'), addForm({ withEmail: false }),
        h('p', null, 'Vous avez déjà une liste ? ', importButton('Importer un fichier'))),
      importPanel()),
    h('section', { class: 'band' }, h('div', { class: 'wrap' },
      h('h2', null, 'Votre liste reste chez vous'),
      h('ul', { class: 'facts' },
        fact('download', 'Elle ne quitte pas cet appareil', 'VigiFuite télécharge les listes publiques de fuites et les compare ici même. Aucun site ne sait lesquels vous utilisez.'),
        fact('shield', 'Elle est chiffrée', 'Votre liste, vos adresses e-mail et vos réglages sont enregistrés dans un fichier illisible sans sa clé.'),
        fact('check', 'Pas de compte à créer', 'VigiFuite est un logiciel libre et gratuit. Il ne vous demande jamais vos mots de passe.')))),
    h('div', { class: 'dock' }, h('div', { class: 'wrap row' },
      h('p', { role: 'status' }, services.length ? `${plural(services.length, 'service choisi', 'services choisis')}` : 'Choisissez au moins un service'),
      button('Commencer la surveillance', { class: 'button strong', disabled: !services.length || busy('welcomed'), onclick: start }, 'next'))),
  ];
}

const start = () => send('welcomed', 'PATCH', 'settings', { welcomed: true });

function pick(name, domain, services, own) {
  const service = own ?? services.find((s) => s.domain === domain);
  const key = `pick-${service?.id ?? domain}`;
  return h('li', { 'data-key': domain || name }, h('button', {
    type: 'button', class: 'pick', 'aria-pressed': String(Boolean(service)), disabled: busy(key),
    onclick: () => run(key, () => (service ? call('DELETE', `services/${service.id}`) : call('POST', 'services', { name, domain }))),
  }, icon(service ? 'check' : 'plus'), name));
}

function fact(name, title, text) {
  return h('li', null, icon(name), h('h3', null, title), h('p', null, text));
}
