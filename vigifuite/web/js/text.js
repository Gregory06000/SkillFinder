// Mise en forme des textes, des nombres et des dates.

const numbers = new Intl.NumberFormat('fr-FR');
const short = new Intl.NumberFormat('fr-FR', { maximumSignificantDigits: 3 });

export const number = (n) => numbers.format(n);

/** plural(3, 'alerte', 'alertes') → « 3 alertes ». En français, 0 et 1 sont au singulier. */
export const plural = (n, one, many) => `${number(n)}\u00a0${n >= 2 ? many : one}`;

/** Nombre de comptes touchés : « 153 millions de comptes ». */
export function accounts(n) {
  if (n >= 1e9) return `${short.format(n / 1e9)}\u00a0milliard${n >= 2e9 ? 's' : ''} de comptes`;
  if (n >= 1e6) return `${short.format(n / 1e6)}\u00a0million${n >= 2e6 ? 's' : ''} de comptes`;
  return plural(n, 'compte', 'comptes');
}

/** « a, b et c » */
export function sentence(items) {
  return items.length < 2 ? (items[0] ?? '') : `${items.slice(0, -1).join(', ')} et ${items.at(-1)}`;
}

/** Première lettre en minuscule, sauf pour les sigles. */
export const lower = (s) => (/^\p{Lu}\p{Lu}/u.test(s) ? s : s.charAt(0).toLowerCase() + s.slice(1));

/** Première lettre en majuscule. */
export const upper = (s) => s.charAt(0).toUpperCase() + s.slice(1);

// Une date sans heure arrive sous la forme « minuit, temps universel ». La
// convertir dans le fuseau de l'utilisateur la décalerait parfois d'un jour.
function zone(date) {
  return /T00:00:00Z$/.test(date) ? { timeZone: 'UTC' } : {};
}

/** « 1er décembre 2026 » */
export function day(date) {
  return new Date(date).toLocaleDateString('fr-FR', { day: 'numeric', month: 'long', year: 'numeric', ...zone(date) }).replace(/^1 /, '1er ');
}

/** « décembre 2026 » */
export function month(date) {
  return new Date(date).toLocaleDateString('fr-FR', { month: 'long', year: 'numeric', ...zone(date) });
}

/** « du 28 novembre au 1er décembre », ou « le 3 décembre » si tout tient dans la journée. */
export function span(from, to) {
  const [a, b] = [new Date(from), new Date(to)];
  const text = (d, options) => d.toLocaleDateString('fr-FR', options).replace(/^1(?= |$)/, '1er');
  const end = text(b, { day: 'numeric', month: 'long' });
  if (midnight(a).getTime() === midnight(b).getTime()) return `le ${end}`;
  return `du ${text(a, a.getMonth() === b.getMonth() ? { day: 'numeric' } : { day: 'numeric', month: 'long' })} au ${end}`;
}

const MINUTE = 60e3, HOUR = 60 * MINUTE;

const midnight = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate());

/** « il y a 3 min », « hier », « le 12 mai 2026 » */
export function ago(date, now = new Date()) {
  const then = new Date(date);
  const gap = now - then;
  if (gap < MINUTE) return 'à l’instant';
  if (gap < HOUR) return `il y a ${Math.floor(gap / MINUTE)}\u00a0min`;
  const days = Math.round((midnight(now) - midnight(then)) / (24 * HOUR));
  if (days <= 0) return `il y a ${Math.floor(gap / HOUR)}\u00a0h`;
  if (days === 1) return 'hier';
  if (days < 7) return `il y a ${days} jours`;
  return `le ${day(date)}`;
}

/** « dans 42 min » */
export function until(date, now = new Date()) {
  const gap = new Date(date) - now;
  if (gap < MINUTE) return 'dans un instant';
  if (gap < HOUR) return `dans ${Math.round(gap / MINUTE)}\u00a0min`;
  const rounded = Math.round(gap / (5 * MINUTE)) * 5; // à 5 minutes près
  const hours = Math.floor(rounded / 60), minutes = rounded % 60;
  return `dans ${hours}\u00a0h${minutes ? ` ${String(minutes).padStart(2, '0')}` : ''}`;
}

/** « 1 h 30 », à partir d'un nombre de minutes. */
export function duration(minutes) {
  if (minutes < 60) return `${minutes}\u00a0minutes`;
  return minutes === 60 ? 'heure' : `${minutes / 60}\u00a0heures`;
}

/** « a•••@exemple.fr » : assez pour s'y retrouver, sans exposer l'adresse à l'écran. */
export function mask(email) {
  const at = email.lastIndexOf('@');
  return at < 1 ? email : `${email[0]}•••${email.slice(at)}`;
}

// Traits d'union où une ligne ne doit pas s'arrêter : « e-mail », « ajoutez-le ».
// Un nom de site (« rendez-vous.fr ») est laissé tel quel, pour rester copiable.
const HYPHEN = /(?<=\p{L})-(?=(?:mails?|je|tu|ils?|elles?|on|nous|vous|les?|la|lui|leur|en|y|moi|ce|ci|là)(?!\.?\p{L}))/giu;

/** Nom du site d'une adresse : « https://www.exemple.fr/page » → « exemple.fr ». */
export const host = (url) => /^https?:\/\/(?:www\.)?([^/:?#]+)/i.exec(url)?.[1].toLowerCase() ?? '';

/** Typographie française : apostrophes courbes, ponctuation jamais seule à la ligne, nombres jamais coupés. */
export const typo = (s) => (s.includes('@') ? s // une adresse doit rester exacte
  : s.replace(/(\p{L})'(?=\p{L})/gu, '$1’').replace(/ (?=[?!:;»])/g, '\u00a0').replace(/« /g, '«\u00a0').replace(/(?<=\d) (?=\d{3}(?!\d))/g, '\u00a0').replace(HYPHEN, '-\u2060'));

/** Texte sans accents ni majuscules, pour les recherches. */
export const fold = (s) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
