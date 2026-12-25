// Mot de passe d'accès, demandé quand VigiFuite est ouvert à d'autres appareils.

import { call } from '../api.js';
import { h } from '../dom.js';
import { busy, button, run, title } from '../ui.js';

export function login() {
  return h('div', { class: 'wrap page reading' }, title('VigiFuite est protégé'),
    h('p', null, 'Saisissez le mot de passe choisi à l’installation.'),
    h('form', { class: 'add', onsubmit: (e) => {
      e.preventDefault();
      const form = e.target;
      run('login', () => call('POST', 'login', { password: form.elements.acces.value })).then((ok) => { form.reset(); if (!ok) form.elements.acces.focus(); });
    } },
    h('div', { class: 'field' }, h('label', { for: 'acces' }, 'Mot de passe'), h('input', { id: 'acces', name: 'acces', type: 'password', required: true, autocomplete: 'current-password' })),
    button('Entrer', { type: 'submit', disabled: busy('login') })));
}
