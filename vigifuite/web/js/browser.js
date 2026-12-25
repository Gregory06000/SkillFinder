// Notifications du navigateur, utiles quand VigiFuite tourne dans un conteneur et
// ne peut pas utiliser celles du système. Elles n'arrivent que si la page est ouverte.

import { app } from './api.js';
import { lower, sentence } from './text.js';

const KEY = 'vigifuite-notifications';
let known = null; // alertes déjà vues depuis l'ouverture de la page

export const available = () => 'Notification' in window && window.isSecureContext;
export const enabled = () => available() && Notification.permission === 'granted' && localStorage.getItem(KEY) === '1';

export async function enable(on) {
  if (on && await Notification.requestPermission() !== 'granted') {
    throw new Error('Votre navigateur a refusé les notifications. Autorisez-les dans les paramètres du site, à gauche de l’adresse.');
  }
  localStorage.setItem(KEY, on ? '1' : '0');
}

/** Signale les alertes apparues depuis la dernière lecture. */
export function announce() {
  const alerts = app.state.alerts.filter((a) => a.status === 'open' && !a.past);
  const fresh = known ? alerts.filter((a) => !known.has(a.id)) : [];
  known = new Set(alerts.map((a) => a.id));
  if (!fresh.length || !enabled()) return;
  const n = new Notification(fresh.length === 1 ? `Fuite de données chez ${fresh[0].subject}` : `${fresh.length} nouvelles fuites de données`, {
    body: fresh.length === 1 ? sentence(fresh[0].data.slice(0, 4).map((d) => lower(d.label))) || 'Données touchées encore inconnues.' : sentence(fresh.map((a) => a.subject)),
    icon: 'img/icone.svg', tag: 'vigifuite',
  });
  n.onclick = () => { window.focus(); location.hash = fresh.length === 1 ? `#/alertes/${fresh[0].id}` : '#/alertes'; n.close(); };
}
