// Tests des modules sans affichage : node --test web/test/*.test.mjs
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readdirSync } from 'node:fs';
import test from 'node:test';

import { decode, parse } from '../js/import.js';
import { sha1 } from '../js/sha1.js';
import * as t from '../js/text.js';

test('empreinte SHA-1 identique à celle de référence', () => {
  for (const s of ['', 'password', 'é€😀', 'x'.repeat(55), 'x'.repeat(56), 'x'.repeat(64), 'y'.repeat(1000)]) {
    assert.equal(sha1(s), createHash('sha1').update(s).digest('hex').toUpperCase());
  }
});

test('nombres et listes en français', () => {
  assert.equal(t.plural(0, 'alerte', 'alertes'), '0\u00a0alerte');
  assert.equal(t.plural(2, 'alerte', 'alertes'), '2\u00a0alertes');
  assert.equal(t.accounts(152445165), '152\u00a0millions de comptes');
  assert.equal(t.accounts(1.5e6), '1,5\u00a0million de comptes');
  assert.equal(t.sentence(['a', 'b', 'c']), 'a, b et c');
  assert.equal(t.sentence(['a']), 'a');
  assert.equal(t.lower('Mots de passe'), 'mots de passe');
  assert.equal(t.lower('IBAN'), 'IBAN');
});

test('typographie française', () => {
  assert.equal(t.typo("L'adresse e-mail est-elle touchée ?"), 'L’adresse e-\u2060mail est-\u2060elle touchée\u00a0?');
  assert.equal(t.typo('Ajoutez-le, « peut-être »'), 'Ajoutez-\u2060le, «\u00a0peut-être\u00a0»');
  assert.equal(t.typo('Depuis 2024, 1 158 463 personnes'), 'Depuis 2024, 1\u00a0158\u00a0463 personnes');
  for (const exact of ['rendez-vous.fr', 'e-mail.fr', "o'neil@exemple.fr"]) assert.equal(t.typo(exact), exact);
});

test('dates', () => {
  assert.equal(t.day('2026-12-01T00:00:00Z'), '1er décembre 2026');
  assert.equal(t.month('2013-10-04T00:00:00Z'), 'octobre 2013');
  const now = new Date(2026, 11, 25, 12, 0);
  assert.equal(t.ago(new Date(2026, 11, 25, 11, 57), now), 'il y a 3\u00a0min');
  assert.equal(t.span(new Date(2026, 11, 19, 18, 0), new Date(2026, 11, 21, 8, 0)), 'du 19 au 21 décembre');
  assert.equal(t.span(new Date(2026, 10, 28), new Date(2026, 11, 1)), 'du 28 novembre au 1er décembre');
  assert.equal(t.span(new Date(2026, 11, 1), new Date(2026, 11, 3)), 'du 1er au 3 décembre');
  assert.equal(t.span(new Date(2026, 11, 3, 1), new Date(2026, 11, 3, 20)), 'le 3 décembre');
  assert.equal(t.ago(new Date(2026, 11, 25, 9, 30), now), 'il y a 2\u00a0h');
  assert.equal(t.ago(new Date(2026, 11, 24, 8, 0), now), 'hier');
  assert.equal(t.ago(new Date(2026, 11, 21, 23, 0), now), 'il y a 4 jours');
  assert.equal(t.until(new Date(2026, 11, 25, 12, 42), now), 'dans 42\u00a0min');
  assert.equal(t.until(new Date(2026, 11, 25, 13, 1), now), 'dans 1\u00a0h');
  assert.equal(t.until(new Date(2026, 11, 25, 13, 58), now), 'dans 2\u00a0h');
  assert.equal(t.until(new Date(2026, 11, 25, 13, 6), now), 'dans 1\u00a0h 05');
});

test('nom du site d’une adresse, même mal formée', () => {
  assert.equal(t.host('https://www.exemple.fr/page?a=b'), 'exemple.fr');
  assert.equal(t.host('http://Presse.exemple.fr:99999'), 'presse.exemple.fr');
  assert.equal(t.host('exemple.fr'), '');
});

test('adresse e-mail masquée', () => {
  assert.equal(t.mask('alice@exemple.fr'), 'a•••@exemple.fr');
});

test('export de VigiFuite', () => {
  const { services } = parse(JSON.stringify({ format: 'vigifuite', version: 1, services: [{ name: 'Netflix', domain: 'netflix.com', links: { password: 'https://x.fr' } }] }));
  assert.deepEqual(services, [{ name: 'Netflix', domain: 'netflix.com', email: '', links: { password: 'https://x.fr' } }]);
  assert.equal(parse("\ufeffnom,domaine,email\n'=1+1,exemple.fr,a@b.fr\n").services[0].name, '=1+1');
});

test('exports des navigateurs : aucun mot de passe n’est conservé', () => {
  const chrome = 'name,url,username,password,note\naccounts.google.com,https://accounts.google.com/signin,alice@gmail.com,SECRET1,\n'
    + 'Netflix,android://abcd==@com.netflix.mediaclient/,alice,SECRET2,\nBox,http://192.168.1.1/,admin,SECRET3,\n';
  const firefox = '"url","username","password","httpRealm","formActionOrigin","guid"\n"https://www.fnac.com","a@b.fr","SECRET4, ""x""",,"","{1}"\n';
  const bitwarden = JSON.stringify({ encrypted: false, items: [{ name: 'GitHub', notes: 'SECRET5', login: { username: 'alice', password: 'SECRET6', uris: [{ uri: 'https://github.com/login' }] } }] });
  const a = parse(chrome);
  assert.deepEqual(a.services.map((s) => [s.name, s.domain, s.email]), [['', 'accounts.google.com', 'alice@gmail.com'], ['Netflix', 'netflix.com', '']]);
  assert.equal(a.skipped, 1);
  assert.deepEqual(parse(firefox).services[0], { name: '', domain: 'fnac.com', email: 'a@b.fr', links: {} });
  assert.deepEqual(parse(bitwarden).services[0], { name: 'GitHub', domain: 'github.com', email: '', links: {} });
  for (const text of [chrome, firefox, bitwarden]) assert.ok(!JSON.stringify(parse(text)).includes('SECRET'));
});

test('listes simples et tableurs français', () => {
  assert.deepEqual(parse('Netflix\nfnac.com\n\nFnac;fnac.com\n').services.map((s) => s.name + '|' + s.domain), ['Netflix|', '|fnac.com', 'Fnac;fnac.com|']);
  assert.deepEqual(parse('Nom;Site web;Adresse e-mail\nLa Poste;laposte.fr;a@b.fr\nLa Poste;laposte.fr;a@b.fr').services.length, 1);
  // Sans en-tête, une colonne inconnue n'est jamais reprise : ce pourrait être un mot de passe.
  assert.ok(!JSON.stringify(parse('Netflix,netflix.com,alice@b.fr,SECRET')).includes('SECRET'));
  const latin = new Uint8Array([...'nom\nCr'].map((c) => c.charCodeAt(0)).concat(0xe9, ...[...'dit'].map((c) => c.charCodeAt(0))));
  assert.equal(parse(decode(latin.buffer)).services[0].name, 'Crédit');
});

test('fichiers inutilisables', () => {
  assert.throws(() => parse('{"encrypted":true}'), /chiffré/);
  assert.throws(() => parse('{"a":'), /abîmé/);
  assert.throws(() => parse(''), /Aucun service/);
  assert.throws(() => parse('{"x":1}'), /liste/);
});

test('tous les écrans se chargent', async () => {
  for (const name of readdirSync(new URL('../js/views/', import.meta.url))) await import(`../js/views/${name}`);
});

test('un doute sur la surveillance n’est jamais présenté comme rassurant', async () => {
  const { situation } = await import('../js/views/home.js');
  const now = Date.parse('2026-12-25T12:00:00Z');
  const see = (source) => situation({ sources: [{ enabled: true, checkedAt: '2026-12-25T11:00:00Z', ...source }] }, [], now);
  assert.equal(see({}).title, 'Rien à signaler');
  assert.equal(see({ enabled: false }).title, 'Surveillance désactivée');
  assert.equal(see({ checkedAt: undefined }).title, 'Première vérification en cours');
  assert.equal(see({ checkedAt: undefined, error: 'délai dépassé' }).title, 'Aucune nouvelle des sources');
  assert.equal(see({ checkedAt: '2026-12-23T11:00:00Z' }).title, 'Aucune nouvelle des sources');
});
