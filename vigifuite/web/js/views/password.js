// Vérification d'un mot de passe, sans jamais le transmettre.

import { call } from '../api.js';
import { h } from '../dom.js';
import { sha1 } from '../sha1.js';
import { number } from '../text.js';
import { busy, button, mark, run, title } from '../ui.js';

let result = null; // nombre d'apparitions, ou null
let visible = false;

/** Cherche la fin de l'empreinte dans la réponse. Les lignes à zéro sont du remplissage. */
export function occurrences(list, suffix) {
  for (const line of list.split('\n')) {
    const [end, count] = line.trim().split(':');
    if (end === suffix) return Number(count);
  }
  return 0;
}

async function check(e) {
  e.preventDefault();
  const form = e.target;
  const input = form.elements.motdepasse;
  const hash = sha1(input.value);
  result = null;
  await run('password', async () => {
    // Seuls cinq caractères sur quarante sortent de la page.
    const list = await call('GET', `passwords/${hash.slice(0, 5)}`);
    result = occurrences(list, hash.slice(5));
    form.reset();
  });
}

export function password() {
  return h('div', { class: 'wrap page reading' },
    title('Tester un mot de passe'),
    h('p', null, 'Vérifiez si l’un de vos mots de passe circule déjà parmi les pirates.'),
    h('form', { class: 'add', onsubmit: check },
      h('div', { class: 'field' },
        h('label', { for: 'motdepasse' }, 'Mot de passe à tester'),
        h('input', { id: 'motdepasse', name: 'motdepasse', type: visible ? 'text' : 'password', required: true, autocomplete: 'off', spellcheck: 'false', autocapitalize: 'none' })),
      button('Tester', { type: 'submit', disabled: busy('password') }, 'search')),
    h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: visible, onchange: (e) => { visible = e.target.checked; document.getElementById('motdepasse').type = visible ? 'text' : 'password'; } }), 'Afficher ce que je tape'),
    h('div', { role: 'status' }, result !== null && verdict(result)),
    h('section', { class: 'panel' }, h('h2', null, 'Votre mot de passe ne quitte pas cette page'),
      h('p', null, 'VigiFuite calcule son empreinte, un code dont on ne peut pas déduire le mot de passe. Il n’en envoie que les 5 premiers caractères au service Pwned Passwords, qui renvoie les centaines d’empreintes commençant de la même façon. La comparaison finale a lieu ici.')));
}

function verdict(n) {
  const found = n > 0;
  return h('div', { class: 'verdict', 'data-level': found ? 3 : 0 }, mark(found ? 3 : 0), h('div', null,
    h('h2', null, found ? `Trouvé ${number(n)} fois dans des fuites` : 'Absent des fuites connues'),
    h('p', null, found
      ? 'Ne l’utilisez plus nulle part : les pirates l’essaient en premier. Changez-le sur tous les sites où il sert.'
      : 'C’est bon signe, mais cela ne prouve pas qu’il est solide. Il doit aussi être long, et différent sur chaque site.')));
}
