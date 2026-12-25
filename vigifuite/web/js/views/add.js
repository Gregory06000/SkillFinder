// Saisie d'un service, avec des suggestions tirées du catalogue embarqué.

import { call } from '../api.js';
import { h } from '../dom.js';
import { added, busy, button, render, run } from '../ui.js';

const form = { name: '', domain: '', email: '', list: [], active: -1, open: false, more: false };
let timer;

function type(e) {
  form.name = e.target.value;
  form.domain = '';
  clearTimeout(timer);
  timer = setTimeout(async () => {
    const asked = form.name.trim();
    const list = asked ? await call('GET', `catalog?q=${encodeURIComponent(asked)}`).catch(() => []) : [];
    if (asked !== form.name.trim()) return; // la saisie a changé entre-temps
    Object.assign(form, { list, active: -1, open: list.length > 0 });
    render();
  }, 120);
}

function choose(s) {
  Object.assign(form, { name: s.name, domain: s.domain, open: false, active: -1 });
  const input = document.getElementById('nom');
  input.value = s.name;
  render();
  // Reste-t-il quelque chose à saisir ? Sinon, le service est ajouté aussitôt.
  if (input.form.email) input.form.email.focus();
  else input.form.requestSubmit();
}

function keys(e) {
  if (!form.open) return;
  const last = form.list.length - 1;
  if (e.key === 'ArrowDown') form.active = form.active >= last ? 0 : form.active + 1;
  else if (e.key === 'ArrowUp') form.active = form.active <= 0 ? last : form.active - 1;
  else if (e.key === 'Enter' && form.active >= 0) choose(form.list[form.active]);
  else if (e.key === 'Escape') form.open = false;
  else return;
  e.preventDefault();
  render();
}

async function submit(e) {
  e.preventDefault();
  const target = e.target;
  const name = form.name.trim();
  // Un nom identique à une suggestion désigne le même service.
  const known = form.domain ? null : form.list.find((s) => s.name.toLowerCase() === name.toLowerCase());
  const ok = await run('add', () => call('POST', 'services', { name, domain: form.domain || known?.domain || '', email: target.email?.value ?? '' }), ({ vague }) => added(name, vague));
  if (!ok) return;
  const email = target.email?.value ?? '';
  target.reset();
  Object.assign(form, { name: '', domain: '', list: [], open: false, active: -1 });
  if (target.email) target.email.value = email; // la même adresse sert souvent pour plusieurs services
  target.nom.focus();
}

/** Formulaire d'ajout. withEmail affiche aussi le champ de l'adresse e-mail. */
export function addForm({ withEmail = true } = {}) {
  return h('form', { class: 'add', onsubmit: submit, 'data-key': 'ajout' },
    h('div', { class: 'field combo' },
      h('label', { for: 'nom' }, 'Nom ou site du service'),
      h('input', {
        id: 'nom', name: 'nom', type: 'text', required: true, maxlength: 80, autocomplete: 'off', spellcheck: 'false', placeholder: 'Netflix, impots.gouv.fr…',
        role: 'combobox', 'aria-autocomplete': 'list', 'aria-controls': 'suggestions', 'aria-expanded': String(form.open),
        'aria-activedescendant': form.active >= 0 ? `suggestion-${form.active}` : null,
        oninput: type, onkeydown: keys, onblur: () => { form.open = false; render(); },
      }),
      h('ul', { id: 'suggestions', role: 'listbox', 'aria-label': 'Services connus', hidden: !form.open },
        form.list.map((s, i) => h('li', { id: `suggestion-${i}`, role: 'option', 'aria-selected': String(i === form.active) },
          // Sans cela, le champ perdrait le focus et la liste se fermerait avant le clic.
          h('button', { type: 'button', tabindex: '-1', onmousedown: (e) => e.preventDefault(), onclick: () => choose(s) }, h('strong', null, s.name), h('span', null, s.domain)))))),
    withEmail && h('div', { class: 'field' },
      h('label', { for: 'email' }, 'Votre adresse e-mail ', h('span', { class: 'help' }, '(facultatif)')),
      h('input', { id: 'email', name: 'email', type: 'email', autocomplete: 'off', placeholder: 'chiffrée, gardée sur cet appareil', maxlength: 254 })),
    button('Ajouter', { type: 'submit', class: 'button', disabled: busy('add') }, 'plus'));
}
