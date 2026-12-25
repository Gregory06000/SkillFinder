// Lecture d'une liste de services : export de VigiFuite, d'un tableur, d'un
// navigateur ou d'un gestionnaire de mots de passe. Tout se passe dans la page :
// les mots de passe éventuellement présents dans le fichier ne sont ni lus, ni
// conservés, ni transmis.

import { fold } from './text.js';

const COLUMNS = {
  name: ['nom', 'name', 'title', 'titre', 'service', 'item name', 'compte', 'account'],
  domain: ['domaine', 'domain', 'site', 'site web', 'website', 'web site', 'url', 'login_uri', 'uri', 'hostname', 'adresse', 'lien'],
  email: ['email', 'e-mail', 'mail', 'courriel', 'adresse e-mail', 'adresse email', 'username', 'login_username', 'user name',
    'identifiant', 'utilisateur', "nom d'utilisateur", 'login', 'user'],
};

const EMAIL = /^[^\s@<>"]+@[^\s@<>"]+\.[^\s@<>"]+$/;
const HOST = /^(?:[a-z][a-z0-9+.-]*:\/\/)?(?:[\w-]+\.)+[a-z]{2,}(?:[/:?#].*)?$/i;

/** Décode un fichier texte, y compris les CSV enregistrés par Excel sous Windows. */
export function decode(buffer) {
  const bytes = new Uint8Array(buffer);
  if (bytes[0] === 0xff && bytes[1] === 0xfe) return new TextDecoder('utf-16le').decode(bytes);
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  } catch {
    return new TextDecoder('windows-1252').decode(bytes);
  }
}

/**
 * Analyse le contenu d'un fichier.
 * Renvoie { services: [{name, domain, email, links}], skipped } ou lève une erreur lisible.
 */
export function parse(text) {
  text = text.replace(/^\ufeff/, '');
  const raw = /^\s*[[{]/.test(text) ? fromJSON(text) : fromCSV(text);
  const services = [];
  const seen = new Set();
  let skipped = 0;
  for (const item of raw) {
    const s = clean(item);
    if (!s) { skipped++; continue; }
    const key = [s.domain || fold(s.name), s.email.toLowerCase()].join('\n');
    if (seen.has(key)) continue;
    seen.add(key);
    services.push(s);
  }
  if (!services.length) throw new Error('Aucun service n’a été trouvé dans ce fichier.');
  return { services, skipped };
}

function clean({ name, domain, email, links }) {
  name = unquote(name); domain = host(unquote(domain)); email = unquote(email);
  if (domain === null) return null;
  if (HOST.test(name)) { // Chrome donne l'adresse du site comme nom
    domain ||= host(name) ?? '';
    name = '';
  }
  if (!name && !domain) return null;
  return { name, domain, email: EMAIL.test(email) ? email : '', links: links ?? {} };
}

// Les exports destinés aux tableurs protègent certaines valeurs par une apostrophe.
const unquote = (v) => String(v ?? '').trim().replace(/^'(?=[=+\-@'\t])/, '');

/** Extrait le nom d'hôte d'une adresse. null : appareil du réseau local, à ignorer. */
function host(value) {
  if (!value) return '';
  const app = /^android:\/\/[^@]*@([\w.]+)/i.exec(value); // application Android enregistrée par Chrome
  if (app) return app[1].split('.').slice(0, 2).reverse().join('.');
  if (/^[a-z][a-z0-9+.-]*:/i.test(value) && !/^https?:/i.test(value) && !/^[\w.-]+:\d+/.test(value)) return '';
  let name;
  try {
    name = new URL(/^https?:/i.test(value) ? value : `https://${value}`).hostname;
  } catch {
    return '';
  }
  name = name.replace(/^www\d?\./, '').replace(/\.$/, '');
  if (/^[\d.]+$/.test(name) || name.startsWith('[') || /(^|\.)(localhost|local|lan|home|internal)$/.test(name)) return null;
  return name.includes('.') ? name : '';
}

function fromJSON(text) {
  let doc;
  try {
    doc = JSON.parse(text);
  } catch {
    throw new Error('Ce fichier JSON est incomplet ou abîmé.');
  }
  if (doc.encrypted) throw new Error('Cet export est chiffré. Refaites-le au format CSV ou JSON non chiffré, puis supprimez-le après l’import.');
  const list = Array.isArray(doc) ? doc : doc.services ?? doc.items ?? doc.sites;
  if (!Array.isArray(list)) throw new Error('Ce fichier JSON ne contient pas de liste de services.');
  return list.map((item) => {
    if (typeof item === 'string') return line([item]);
    const login = item.login ?? {}; // Bitwarden
    return {
      name: item.name ?? item.nom ?? item.title,
      domain: item.domain ?? item.domaine ?? item.url ?? item.website ?? login.uris?.[0]?.uri,
      email: item.email ?? login.username ?? item.username,
      links: item.links && typeof item.links === 'object' ? item.links : {},
    };
  });
}

function fromCSV(text) {
  const rows = cells(text, separator(text));
  if (!rows.length) return [];
  const head = rows[0].map((c) => fold(c.trim()));
  const at = {};
  for (const [field, names] of Object.entries(COLUMNS)) {
    const best = names.map((n) => head.indexOf(n)).find((i) => i >= 0);
    if (best !== undefined) at[field] = best;
  }
  if (at.name === undefined && at.domain === undefined) return rows.map(line);
  return rows.slice(1).map((r) => ({ name: r[at.name], domain: r[at.domain], email: r[at.email] }));
}

/** Lit une ligne sans en-tête. Seules des valeurs reconnues sont gardées. */
function line(row) {
  const out = { name: '', domain: '', email: '' };
  row.map((c) => c.trim()).forEach((c, i) => {
    if (!out.email && EMAIL.test(c)) out.email = c;
    else if (!out.domain && HOST.test(c)) out.domain = c;
    else if (i === 0) out.name = c;
  });
  return out;
}

function separator(text) {
  const first = text.slice(0, text.search(/\r|\n|$/));
  return [',', ';', '\t'].map((s) => [first.split(s).length, s]).sort((a, b) => b[0] - a[0])[0][1];
}

/** Découpe un CSV en lignes et en colonnes, guillemets compris. */
function cells(text, sep) {
  const rows = [];
  let row = [], cell = '', quoted = false;
  const endCell = () => { row.push(cell); cell = ''; };
  const endRow = () => { endCell(); if (row.some((c) => c.trim())) rows.push(row); row = []; };
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (quoted) {
      if (c !== '"') cell += c;
      else if (text[i + 1] === '"') { cell += '"'; i++; } else quoted = false;
    } else if (c === '"' && !cell) quoted = true;
    else if (c === sep) endCell();
    else if (c === '\n') endRow();
    else if (c !== '\r') cell += c;
  }
  endRow();
  return rows;
}
