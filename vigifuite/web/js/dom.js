// Construction et mise à jour de la page. Aucun texte n'est jamais interprété
// comme du HTML : un nom de service ou un titre d'article reste du texte.

import { typo } from './text.js';

const LINK = /^(https?:|tel:|mailto:|#|\/api\/|\/licences\.txt$)/i;
const HANDLERS = ['onclick', 'onmousedown', 'oninput', 'onchange', 'onsubmit', 'onkeydown', 'onblur', 'onfocus'];
const SVG = 'http://www.w3.org/2000/svg';

/** Crée un élément : h('a', {href: '#/', class: 'x'}, 'texte', autreElement). */
export function h(tag, props, ...children) {
  const el = document.createElement(tag);
  for (const [name, value] of Object.entries(props ?? {})) set(el, name, value);
  append(el, children);
  return el;
}

function set(el, name, value) {
  if (value === null || value === undefined || value === false) return;
  if (HANDLERS.includes(name)) el[name] = value;
  else if (name === 'style') for (const [p, v] of Object.entries(value)) el.style.setProperty(p, v);
  else if (name === 'checked') el.checked = true;
  else if (name === 'href' && !LINK.test(value)) return; // jamais de « javascript: »
  else el.setAttribute(name, value === true ? '' : value);
}

function append(el, children) {
  for (const c of children.flat(Infinity)) {
    if (c === null || c === undefined || c === false || c === '') continue;
    el.append(c instanceof Node ? c : document.createTextNode(typo(String(c))));
  }
}

/** Crée une image vectorielle à partir de tracés : [['path', {d: '…'}], …]. */
export function svg(box, shapes, props) {
  const el = document.createElementNS(SVG, 'svg');
  el.setAttribute('viewBox', box);
  el.setAttribute('aria-hidden', 'true');
  for (const [k, v] of Object.entries(props ?? {})) el.setAttribute(k, v);
  for (const [tag, attrs] of shapes) {
    const s = document.createElementNS(SVG, tag);
    for (const [k, v] of Object.entries(attrs)) s.setAttribute(k, v);
    el.append(s);
  }
  return el;
}

/**
 * Remplace le contenu d'un élément en ne touchant qu'à ce qui a changé. La saisie
 * en cours, la position dans la page et l'élément actif sont conservés.
 */
export function patch(target, ...children) {
  const next = document.createElement('div');
  append(next, children);
  morphChildren(target, next);
}

const keyOf = (n) => (n.nodeType === 1 ? n.getAttribute('data-key') : null);

function morphChildren(from, to) {
  const keyed = new Map();
  for (const c of from.children) if (keyOf(c)) keyed.set(keyOf(c), c);
  let current = from.firstChild;
  for (const wanted of [...to.childNodes]) {
    const key = keyOf(wanted);
    let match = key ? keyed.get(key) : current && !keyOf(current) ? current : null;
    if (match && match.nodeName !== wanted.nodeName) match = null;
    if (!match) {
      from.insertBefore(wanted, current);
      continue;
    }
    if (match === current) current = current.nextSibling;
    else from.insertBefore(match, current);
    morph(match, wanted);
  }
  while (current) {
    const following = current.nextSibling;
    current.remove();
    current = following;
  }
}

function morph(old, wanted) {
  if (old.nodeType !== 1) {
    if (old.data !== wanted.data) old.data = wanted.data;
    return;
  }
  for (const { name, value } of wanted.attributes) {
    if (name !== 'style' && old.getAttribute(name) !== value) old.setAttribute(name, value);
  }
  for (const { name } of [...old.attributes]) {
    // L'utilisateur ouvre et ferme lui-même les sections repliables.
    if (name !== 'style' && name !== 'open' && !wanted.hasAttribute(name)) old.removeAttribute(name);
  }
  if (old.style.cssText !== wanted.style.cssText) old.style.cssText = wanted.style.cssText;
  for (const name of HANDLERS) if (old[name] !== wanted[name]) old[name] = wanted[name];
  if (old.localName === 'input' && old.checked !== wanted.checked) old.checked = wanted.checked;
  morphChildren(old, wanted);
  if (old.localName === 'select' && document.activeElement !== old) old.value = wanted.value;
}
