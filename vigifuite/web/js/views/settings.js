// Réglages : surveillance, notifications, téléphone, clé facultative, application.

import { app, call, forget, refresh } from '../api.js';
import * as browser from '../browser.js';
import { h } from '../dom.js';
import { ago, day, duration, number, plural, span } from '../text.js';
import { badge, busy, button, confirm, field, out, render, run, send, title, toast, toggle } from '../ui.js';
import { phone } from './phone.js';

const save = (key, body, success) => send(key, 'PATCH', 'settings', body, success);
const locked = (id) => app.state.settings.locked.includes(id);
const imposed = () => h('p', { class: 'note' }, 'Réglage fixé par une variable d’environnement au lancement de VigiFuite.');

export function settings() {
  return h('div', { class: 'wrap page settings' }, title('Réglages'),
    monitoring(), notifications(), section('telephone', 'Téléphone', phone()), hibp(), application(), about());
}

const section = (id, name, ...content) => h('section', { class: 'block', 'aria-labelledby': id, 'data-key': id }, h('h2', { id, tabindex: '-1' }, name), content);

// --- Surveillance ---

function monitoring() {
  const { settings: s, sources } = app.state;
  return section('surveillance', 'Surveillance',
    toggle({ id: 'actif', label: 'Vérifier automatiquement', help: s.paused ? 'La surveillance est en pause : vous ne serez pas prévenu.' : 'VigiFuite interroge les sources en tâche de fond.', checked: !s.paused, onchange: (v) => save('paused', { paused: !v }) }),
    h('div', { class: 'field' }, h('label', { for: 'intervalle' }, 'Fréquence'),
      h('select', { id: 'intervalle', onchange: (e) => save('interval', { interval: Number(e.target.value) }, 'Fréquence enregistrée.') },
        [30, 60, 180, 360, 720, 1440].map((m) => h('option', { value: m, selected: m === s.interval }, `Toutes les ${duration(m)}`.replace('Toutes les heure', 'Toutes les heures'))))),
    h('h3', null, 'Sources'),
    h('p', { class: 'help' }, 'VigiFuite télécharge leurs listes complètes et ne leur dit jamais quels services vous surveillez.'),
    h('ul', { class: 'sources' }, sources.map((src) => h('li', { 'data-key': src.id },
      toggle({ id: `source-${src.id}`, label: src.name, help: src.about, checked: src.enabled, disabled: busy(`source-${src.id}`), onchange: (enabled) => save(`source-${src.id}`, { source: { id: src.id, enabled } }) }),
      h('p', { class: src.enabled && src.error ? 'small error-text' : 'small' }, state(src))))));
}

function state(src) {
  if (!src.enabled) return 'Désactivée';
  const seen = src.checkedAt ? `Vérifiée ${ago(src.checkedAt)}, ${plural(src.count, 'fuite ou article', 'fuites ou articles')}` : 'Pas encore vérifiée';
  const missed = src.missed ? ` VigiFuite n’a pas pu la suivre ${span(src.missed.from, src.missed.to)} : des fuites ont pu lui échapper.` : '';
  return `${src.error ? `${src.error}. ` : ''}${seen}.${missed}`;
}

// --- Notifications ---

function notifications() {
  const s = app.state.settings;
  const channel = (id) => s.channels.find((c) => c.id === id);
  return section('notifications', 'Notifications',
    h('p', null, 'Toute nouvelle fuite apparaît dans VigiFuite. Choisissez où être prévenu en plus.'),
    desktop(channel('desktop')),
    webhook(channel('discord'), 'Dans Discord, ouvrez les paramètres d’un salon, puis Intégrations, Webhooks, Nouveau webhook, et copiez son adresse.', 'https://discord.com/api/webhooks/…'),
    webhook(channel('slack'), ['Créez un « Incoming Webhook » sur ', out('https://api.slack.com/messaging/webhooks', 'api.slack.com'), ', puis copiez son adresse.'], 'https://hooks.slack.com/services/…'),
    telegram(channel('telegram')),
    mail(channel('mail')),
    h('h3', null, 'Quand me prévenir ?'),
    h('div', { class: 'field' }, h('label', { for: 'gravite' }, 'Gravité minimale'),
      h('select', { id: 'gravite', onchange: (e) => save('from', { notifyFrom: Number(e.target.value) }, 'Réglage enregistré.') },
        [[1, 'Toutes les fuites'], [2, 'Gravité élevée ou critique'], [3, 'Gravité critique seulement']].map(([v, label]) => h('option', { value: v, selected: v === s.notifyFrom }, label)))),
    toggle({ id: 'confirmees', label: 'Ignorer les fuites non confirmées', help: 'Certaines sont annoncées par des pirates sans être vérifiées. Elles resteront visibles dans VigiFuite.', checked: s.confirmedOnly, onchange: (v) => save('confirmed', { confirmedOnly: v }) }),
    toggle({ id: 'discret', label: 'Messages discrets', help: 'Discord, Slack, Telegram et l’e-mail annonceront une fuite sans nommer le service. Vos adresses e-mail n’y figurent jamais.', checked: s.discreet, onchange: (v) => save('discreet', { discreet: v }) }));
}

function box(c, content, open) {
  const state = c.error ? badge(2, 'Erreur') : c.enabled && c.available ? badge(0, 'Activé') : h('span', { class: 'help' }, c.available ? 'Désactivé' : 'Indisponible');
  return h('details', { class: 'channel', 'data-key': c.id, open }, h('summary', null, h('strong', null, c.name), state),
    locked(c.id) && imposed(), content,
    c.error && h('p', { class: 'error-text' }, `Dernier envoi : ${c.error}.`, c.pending > 0 && ' Un nouvel essai est prévu.'),
    !c.error && c.sentAt && h('p', { class: 'small' }, `Dernier message envoyé ${ago(c.sentAt)}.`));
}

const enable = (c, id) => toggle({ id: `actif-${id}`, label: 'Activer ce canal', checked: c.enabled, disabled: locked(id) || busy(id), onchange: (enabled) => save(id, id === 'desktop' ? { desktop: enabled } : { [id]: { enabled } }) });
const test = (id) => button(busy(`test-${id}`) ? 'Envoi…' : 'Envoyer un essai', { class: 'button quiet', disabled: busy(`test-${id}`), onclick: () => send(`test-${id}`, 'POST', `channels/${id}/test`, undefined, 'Message d’essai envoyé.') });

function desktop(c) {
  if (c.available) return box(c, [enable(c, 'desktop'), h('div', { class: 'row' }, test('desktop'))]);
  return box({ ...c, name: 'Notification du navigateur', available: browser.available(), enabled: browser.enabled() }, browser.available()
    ? toggle({ id: 'navigateur', label: 'Afficher les notifications du navigateur', help: 'Elles n’arrivent que si cette page reste ouverte dans un onglet.', checked: browser.enabled(), onchange: (on) => run('browser', () => browser.enable(on)) })
    : h('p', null, 'Les notifications du système ne sont pas accessibles ici. Choisissez un autre canal ci-dessous.'));
}

function webhook(c, help, placeholder) {
  return box(c, [
    c.ready && enable(c, c.id),
    h('p', null, help),
    h('form', { onsubmit: (e) => {
      e.preventDefault();
      const form = e.target;
      save(c.id, { [c.id]: { url: form.elements[`${c.id}-url`].value.trim(), enabled: true } }, `${c.name} est activé. Envoyez un essai pour vérifier.`).then((ok) => ok && form.reset());
    } },
    field({ id: `${c.id}-url`, label: 'Adresse du webhook', type: 'password', required: true, disabled: locked(c.id), placeholder: c.ready ? 'Enregistrée (chiffrée). Collez-en une autre pour la remplacer.' : placeholder }),
    h('div', { class: 'row' }, button('Enregistrer', { type: 'submit', disabled: locked(c.id) || busy(c.id) }), c.ready && test(c.id),
      c.ready && !locked(c.id) && button('Oublier', { class: 'button quiet', onclick: () => save(c.id, { [c.id]: { url: '' } }, 'Adresse effacée.') }))),
  ]);
}

let chats = null;

function telegram(c) {
  const find = () => run('chats', async () => {
    chats = await call('GET', 'telegram/chats');
    if (!chats.length) throw new Error('Aucun message reçu. Écrivez « bonjour » à votre bot dans Telegram, puis réessayez.');
    if (chats.length === 1) await call('PATCH', 'settings', { telegram: { chatId: chats[0].id, enabled: true } });
  }, () => (chats.length === 1 ? `Conversation avec ${chats[0].name} choisie.` : ''));
  return box(c, [
    c.ready && c.chatId && enable(c, 'telegram'),
    h('ol', { class: 'howto' },
      h('li', null, 'Dans Telegram, écrivez à ', out('https://t.me/BotFather', '@BotFather'), ', envoyez ', h('code', null, '/newbot'), ' et suivez ses instructions.',
        h('form', { onsubmit: (e) => {
          e.preventDefault();
          const form = e.target;
          save('telegram', { telegram: { token: form.elements['telegram-jeton'].value.trim() } }, 'Jeton enregistré.').then((ok) => { if (ok) { form.reset(); chats = null; } });
        } },
        field({ id: 'telegram-jeton', label: 'Jeton donné par @BotFather', type: 'password', required: true, disabled: locked('telegram'), placeholder: c.ready ? 'Enregistré (chiffré)' : '123456789:AAE…' }),
        button('Enregistrer', { type: 'submit', class: 'button quiet', disabled: locked('telegram') || busy('telegram') }))),
      h('li', null, 'Envoyez un message à votre bot, puis cliquez ici. ',
        button(busy('chats') ? 'Recherche…' : 'Trouver ma conversation', { class: 'button quiet', disabled: !c.ready || locked('telegram') || busy('chats'), onclick: find }),
        chats?.length > 1 && h('ul', { class: 'choices' }, chats.map((chat) => h('li', null, h('label', null,
          h('input', { type: 'radio', name: 'chat', checked: chat.id === c.chatId, onchange: () => save('telegram', { telegram: { chatId: chat.id, enabled: true } }, `Conversation avec ${chat.name} choisie.`) }), chat.name)))),
        c.chatId && h('p', { class: 'small' }, `Conversation choisie : ${chats?.find((x) => x.id === c.chatId)?.name ?? c.chatId}.`))),
    h('div', { class: 'row' }, c.chatId && test('telegram'),
      c.ready && !locked('telegram') && button('Oublier', { class: 'button quiet', onclick: () => { chats = null; save('telegram', { telegram: { token: '' } }, 'Jeton effacé.'); } })),
  ]);
}

// Serveurs d'envoi les plus courants. Les autres se trouvent dans l'aide du fournisseur.
const SERVERS = [[/@gmail\.com$/, 'smtp.gmail.com', 587], [/@(icloud|me|mac)\.com$/, 'smtp.mail.me.com', 587], [/@yahoo\./, 'smtp.mail.yahoo.com', 465], [/@(orange|wanadoo)\.fr$/, 'smtp.orange.fr', 465], [/@free\.fr$/, 'smtp.free.fr', 465]];

function guess(e) {
  const { form } = e.target;
  const known = SERVERS.find(([re]) => re.test(e.target.value.trim().toLowerCase()));
  if (!known || form.elements['mail-serveur'].value) return;
  form.elements['mail-serveur'].value = known[1];
  form.elements['mail-port'].value = known[2];
  form.elements['mail-compte'].value ||= e.target.value.trim();
}

function mail(c) {
  const off = locked('mail');
  return box(c, [
    c.host && c.to && enable(c, 'mail'),
    h('p', null, 'VigiFuite envoie l’e-mail depuis votre propre boîte. Gmail, iCloud et Yahoo demandent un « mot de passe d’application », à créer dans les paramètres de sécurité de votre compte.'),
    h('form', { onsubmit: (e) => {
      e.preventDefault();
      const f = e.target.elements;
      const password = f['mail-motdepasse'].value;
      save('mail', { mail: {
        to: f['mail-vers'].value.trim(), host: f['mail-serveur'].value.trim(), port: Number(f['mail-port'].value), username: f['mail-compte'].value.trim(),
        ...(password ? { password } : {}), from: f['mail-compte'].value.includes('@') ? f['mail-compte'].value.trim() : f['mail-vers'].value.trim(), enabled: true,
      } }, 'E-mail activé. Envoyez un essai pour vérifier.').then((ok) => { if (ok) f['mail-motdepasse'].value = ''; });
    } },
    h('div', { class: 'grid' },
      field({ id: 'mail-vers', label: 'Envoyer à', type: 'email', required: true, value: c.to ?? '', disabled: off, onblur: guess, placeholder: 'vous@exemple.fr' }),
      field({ id: 'mail-serveur', label: 'Serveur d’envoi (SMTP)', required: true, value: c.host ?? '', disabled: off, placeholder: 'smtp.exemple.fr' }),
      field({ id: 'mail-port', label: 'Port', type: 'number', min: 1, max: 65535, required: true, value: c.port || 465, disabled: off }),
      field({ id: 'mail-compte', label: 'Identifiant', value: c.username ?? '', disabled: off, help: 'Souvent votre adresse complète.' }),
      field({ id: 'mail-motdepasse', label: 'Mot de passe', type: 'password', autocomplete: 'new-password', disabled: off, placeholder: c.ready ? 'Enregistré (chiffré)' : '' })),
    h('div', { class: 'row' }, button('Enregistrer', { type: 'submit', disabled: off || busy('mail') }), c.host && c.to && test('mail'),
      c.host && !off && button('Oublier', { class: 'button quiet', onclick: () => save('mail', { mail: { enabled: false, host: '', username: '', password: '', from: '', to: '' } }, 'Réglages effacés.') }))),
  ]);
}

// --- Have I Been Pwned ---

function hibp() {
  const { hibp: k } = app.state.settings;
  const { account: a } = k;
  const addresses = new Set(app.state.services.map((s) => s.email?.toLowerCase()).filter(Boolean)).size;
  return section('hibp', 'Rechercher mes adresses e-mail (facultatif)',
    h('p', null, 'Sans clé, VigiFuite sait quels sites ont fuité. Avec une clé payante de Have I Been Pwned, il sait aussi si votre adresse figure dans ces fuites, et écarte les alertes qui ne vous concernent pas.'),
    locked('hibpKey') && imposed(),
    k.key && h('div', { class: 'note' },
      a.error ? h('p', { class: 'error-text' }, `${a.error}.`)
        : a.plan ? h('p', null, h('strong', null, `Abonnement ${a.plan}`), `, ${plural(a.rpm, 'recherche', 'recherches')} par minute. `, a.anonymous ? 'La recherche anonyme est disponible : vos adresses ne sont jamais transmises.' : 'Cette offre ne permet pas la recherche anonyme.')
          : h('p', null, 'Clé enregistrée. Elle sera contrôlée lors de la prochaine vérification.'),
      h('p', { class: 'small' }, addresses ? `${number(Math.min(k.checked, addresses))} sur ${plural(addresses, 'adresse recherchée', 'adresses recherchées')}.` : 'Ajoutez votre adresse e-mail à un service pour lancer une recherche.',
        k.error && ` Dernière erreur : ${k.error}.`)),
    k.key && a.plan && !a.anonymous && toggle({
      id: 'accord', label: 'Autoriser l’envoi de mes adresses à Have I Been Pwned', checked: k.sendEmails, onchange: (v) => save('consent', { sendEmails: v }),
      help: 'Votre offre exige l’adresse complète. Sans votre accord, aucune recherche n’est faite. Ce site indépendant, basé en Australie, est la référence du domaine.',
    }),
    h('form', { onsubmit: (e) => {
      e.preventDefault();
      const form = e.target;
      save('key', { hibpKey: form.elements['hibp-cle'].value.trim() }, 'Clé enregistrée.').then((ok) => ok && form.reset());
    } },
    field({ id: 'hibp-cle', label: 'Clé Have I Been Pwned', type: 'password', required: true, disabled: locked('hibpKey'), placeholder: k.key ? 'Enregistrée (chiffrée). Collez-en une autre pour la remplacer.' : '' }),
    h('div', { class: 'row' }, button('Enregistrer la clé', { type: 'submit', disabled: locked('hibpKey') || busy('key') }),
      k.key && !locked('hibpKey') && button('Oublier la clé', { class: 'button quiet', onclick: () => save('key', { hibpKey: '', sendEmails: false }, 'Clé effacée.') }),
      out('https://haveibeenpwned.com/API/Key', 'Obtenir une clé'))));
}

// --- Application ---

const PROTECTION = {
  passphrase: 'Vos données sont chiffrées avec votre phrase secrète, demandée à chaque lancement.',
  dpapi: 'Vos données sont chiffrées. La clé est protégée par votre session Windows : le fichier est illisible sur un autre ordinateur.',
  keyfile: 'Vos données sont chiffrées. La clé est enregistrée dans un fichier à part, lisible par vous seul.',
};

function application() {
  const { about: a, phone: p, services } = app.state;
  return section('application', 'Application',
    a.autostart !== undefined && toggle({ id: 'demarrage', label: 'Lancer VigiFuite au démarrage de l’ordinateur', help: 'Recommandé : la surveillance ne fonctionne que si VigiFuite est lancé.', checked: a.autostart, disabled: busy('autostart'), onchange: (enabled) => send('autostart', 'PUT', 'autostart', { enabled }) }),
    h('p', null, PROTECTION[a.protection]),
    h('div', { class: 'row' },
      h('a', { class: 'button quiet', href: '/api/log', download: '' }, 'Télécharger le journal'),
      a.password && button('Se déconnecter', { class: 'button quiet', onclick: async () => { await call('POST', 'logout').catch((e) => toast(e.message, true)); forget(); await refresh(); render(); } }),
      a.quit && button('Arrêter VigiFuite', { class: 'button quiet', onclick: quit }),
      !p.here && button('Effacer toutes mes données', { class: 'button quiet danger-text', onclick: () => erase(services.length) })));
}

async function quit() {
  if (!await confirm({ title: 'Arrêter VigiFuite ?', text: 'Vos services ne seront plus surveillés jusqu’au prochain lancement.', action: 'Arrêter' })) return;
  await call('POST', 'quit').catch(() => {});
  app.stopped = true;
  render();
}

async function erase(n) {
  if (!await confirm({ title: 'Effacer toutes vos données ?', text: `${n ? `Vos ${plural(n, 'service', 'services')}, vos` : 'Vos'} alertes et vos réglages seront supprimés définitivement. Pensez à exporter votre liste si vous voulez la garder.`, action: 'Tout effacer', danger: true })) return;
  if (await send('reset', 'POST', 'reset', undefined, 'Toutes vos données ont été effacées.')) location.hash = '#/';
}

function about() {
  const { about: a, sources } = app.state;
  const list = (items) => h('ul', { class: 'links' }, items.map((x) => h('li', null, x)));
  return section('apropos', 'À propos',
    h('p', null, `VigiFuite ${a.version}, logiciel libre sous licence MIT. Il s’appuie sur le travail de ces projets, merci à eux. `, h('a', { href: '/licences.txt', target: '_blank' }, 'Lire les licences')),
    h('h3', null, 'Sources des alertes'),
    list(sources.map((s) => [out(s.site, s.name), s.id === 'hibp' && [' · licence ', out('https://creativecommons.org/licenses/by/4.0/deed.fr', 'CC BY 4.0')]])),
    h('h3', null, 'Liens d’action'),
    h('p', { class: 'help' }, `${number(a.catalog)} services connus, catalogue du ${day(`${a.generated}T00:00:00Z`)}.`),
    list(a.origins.map((o) => [o.url ? out(o.url, o.name) : o.name, ` · licence ${o.licence}`])));
}
