// Dialogue avec l'application locale.

export const app = {
  state: null,    // dernières données reçues
  offline: false, // l'application ne répond plus
  locked: false,  // mot de passe d'accès demandé
  hint: '',       // où le trouver
};

let tag = '';

/** Appelle l'API. Lève une erreur dont le message est destiné à l'utilisateur. */
export async function call(method, path, body) {
  let res;
  try {
    res = await fetch(`/api/${path}`, {
      method,
      cache: 'no-store',
      headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new Error('VigiFuite ne répond plus. Vérifiez que l’application est toujours lancée.');
  }
  const type = res.headers.get('Content-Type') ?? '';
  const content = type.includes('json') ? await res.json() : await res.text();
  if (res.status === 401 && path !== 'login') lock(content.error);
  if (!res.ok) throw new Error(content.error ?? 'Une erreur inattendue est survenue.');
  return content;
}

/** Relit l'état de l'application. Renvoie true si quelque chose a changé. */
export async function refresh() {
  const before = [app.offline, app.locked].join();
  try {
    const res = await fetch('/api/state', { cache: 'no-store', headers: tag ? { 'If-None-Match': tag } : {} });
    app.offline = false;
    app.locked = false;
    if (res.status === 401) lock((await res.json().catch(() => ({}))).error);
    if (res.ok) {
      tag = res.headers.get('ETag') ?? '';
      app.state = await res.json();
      return true;
    }
  } catch {
    app.offline = true;
  }
  return before !== [app.offline, app.locked].join();
}

function lock(hint) {
  app.locked = true;
  app.hint = hint ?? '';
}

/** Oublie les données affichées, après une déconnexion. */
export function forget() {
  app.state = null;
  tag = '';
}
