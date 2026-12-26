// Accès depuis un téléphone : mot de passe, code à scanner, aide.

import { app } from '../api.js';
import { h } from '../dom.js';
import { plural } from '../text.js';
import { busy, button, field, render, send } from '../ui.js';

let changing = false; // formulaire ouvert pour changer de mot de passe
let picked = '';      // autre adresse à essayer

/** Contenu de la partie « Téléphone » des réglages. */
export function phone() {
  const p = app.state.phone;
  if (p.here) {
    return [h('p', null, 'Vous utilisez VigiFuite par cet accès. Pour le retrouver facilement, ajoutez cette page à l’écran d’accueil : bouton Partager sur iPhone, menu ⋮ de Chrome sur Android.'),
      h('p', { class: 'help' }, 'Le mot de passe se change sur l’ordinateur où VigiFuite est installé.')];
  }
  if (p.open) return opened(p);
  if (!p.settable) return h('p', null, 'Ici, cet accès dépend de la configuration de VigiFuite. La partie « Serveur domestique ou NAS » du guide explique comment l’ouvrir.');
  return [
    h('p', null, 'Lisez vos alertes et agissez depuis votre téléphone, quand il est connecté à la même box que cet ordinateur.'),
    p.error && h('p', { class: 'error-text' }, `Cet accès est en panne : ${p.error}.`),
    choose('Mot de passe à choisir', 'Ouvrir sur mon téléphone', 'Accès ouvert. Scannez le code avec votre téléphone.', 'mobile'),
    h('p', { class: 'help' }, 'La connexion entre les deux appareils n’est pas chiffrée. Ouvrez cet accès chez vous, jamais sur un Wi-Fi public.'),
  ];
}

/** Le formulaire ou le bouton utilisé a disparu : le clavier repart du titre. */
function done() {
  changing = false;
  render();
  document.getElementById('telephone')?.focus();
}

function choose(label, action, success, drawing) {
  return h('form', { 'data-key': 'motdepasse', onsubmit: (e) => {
    e.preventDefault();
    const form = e.target;
    send('phone', 'PUT', 'phone', { password: form.elements['telephone-motdepasse'].value }, success).then((ok) => {
      if (!ok) return;
      form.reset();
      done();
    });
  } },
  field({ id: 'telephone-motdepasse', label, type: 'password', minlength: 8, required: true, autocomplete: 'new-password', help: '8 caractères au moins, différent de vos autres mots de passe. Le téléphone le demandera une fois par mois.' }),
  h('label', { class: 'check' }, h('input', { type: 'checkbox', onchange: (e) => { document.getElementById('telephone-motdepasse').type = e.target.checked ? 'text' : 'password'; } }), 'Afficher ce que je tape'),
  button(busy('phone') ? 'Un instant…' : action, { type: 'submit', disabled: busy('phone') }, drawing));
}

function opened(p) {
  const url = p.urls.includes(picked) ? picked : p.urls[0];
  const reached = app.state.settings.channels.some((c) => c.enabled && c.id !== 'desktop');
  return [
    url ? pairing(url, p) : h('p', { class: 'note' }, 'Cet ordinateur n’est relié à aucun réseau local. Connectez-le à votre box, en Wi-Fi ou par câble : le code à scanner apparaîtra ici.'),
    h('p', null, h('strong', null, p.devices ? `${plural(p.devices, 'appareil connecté', 'appareils connectés')}.` : 'Aucun appareil connecté pour l’instant.'),
      p.devices > 1 && ' Un même téléphone peut compter plusieurs fois.',
      !reached && ' Cet accès n’envoie pas de notification : pour être prévenu où que vous soyez, activez aussi Telegram, Discord, Slack ou l’e-mail ci-dessus.'),
    url && help(url, p),
    changing && choose('Nouveau mot de passe', 'Enregistrer', 'Mot de passe changé. Saisissez-le sur votre téléphone.'),
    p.settable && h('div', { class: 'row' },
      button(changing ? 'Garder le mot de passe actuel' : 'Changer le mot de passe', { class: 'button quiet', onclick: () => { changing = !changing; render(); } }),
      button('Fermer cet accès', { class: 'button quiet', disabled: busy('phone'), onclick: () => { send('phone', 'DELETE', 'phone', undefined, 'Accès fermé. Votre téléphone ne peut plus se connecter.').then((ok) => ok && done()); } })),
  ];
}

const shown = (url) => url.replace(/\/$/, '');

function pairing(url, p) {
  return h('div', { class: 'pairing' },
    h('img', { src: `/api/phone/code.svg?url=${encodeURIComponent(url)}`, alt: `Code QR de l’adresse ${shown(url)}`, width: 224, height: 224 }),
    h('ol', { class: 'howto' },
      h('li', null, 'Connectez le téléphone au Wi-Fi de la même box.'),
      h('li', null, 'Scannez ce code avec son appareil photo, ou tapez ', h('code', null, shown(url)), ' dans son navigateur.'),
      h('li', null, p.settable ? 'Saisissez le mot de passe que vous avez choisi.' : 'Saisissez le mot de passe d’accès de VigiFuite.')),
    p.settable && h('p', { class: 'small' }, 'Si l’ordinateur demande d’autoriser VigiFuite à communiquer sur le réseau, acceptez.'));
}

const firewall = {
  windows: 'Dans « Sécurité Windows », ouvrez « Pare-feu et protection du réseau », puis « Autoriser une application via le pare-feu », et cochez VigiFuite. Votre réseau doit aussi être réglé comme « réseau privé » dans les paramètres de Windows.',
  darwin: 'Dans « Réglages Système », ouvrez « Réseau », puis « Coupe-feu ». S’il est activé, cliquez sur « Options » et autorisez les connexions vers VigiFuite.',
  linux: 'Si l’ordinateur a un pare-feu, autorisez-y le port indiqué après les deux-points de l’adresse.',
};

function help(url, p) {
  return h('details', { 'data-key': 'aide' }, h('summary', null, 'La page ne s’ouvre pas sur le téléphone ?'),
    h('ul', { class: 'hints' },
      h('li', null, 'Le téléphone doit utiliser le Wi-Fi de la box, et non ses données mobiles ou un réseau « invité ».'),
      h('li', null, 'Coupez le VPN, sur le téléphone comme sur l’ordinateur.'),
      h('li', null, 'Elle s’ouvrait avant ? L’adresse de l’ordinateur a pu changer : scannez de nouveau le code.'),
      p.settable && firewall[p.system] && h('li', null, firewall[p.system]),
      p.urls.length > 1 && h('li', null, h('label', { for: 'telephone-adresse' }, 'Essayez une autre adresse de cet ordinateur : '),
        h('select', { id: 'telephone-adresse', onchange: (e) => { picked = e.target.value; render(); } },
          p.urls.map((u) => h('option', { value: u, selected: u === url }, shown(u)))))));
}
