const KEY_SERVER = 'galaxie-server-url';
const KEY_TOKEN = 'galaxie-auth-token';

export function isNativeApp(): boolean {
  return (
    '__TAURI_INTERNALS__' in window ||
    '__TAURI__' in window ||
    window.location.protocol === 'tauri:' ||
    window.location.hostname === 'tauri.localhost' ||
    window.location.hostname.endsWith('.tauri.localhost')
  );
}

export function getServerUrl(): string {
  return (localStorage.getItem(KEY_SERVER) || '').replace(/\/+$/, '');
}

export function setServerUrl(url: string): void {
  const clean = url.trim().replace(/\/+$/, '');
  if (clean) localStorage.setItem(KEY_SERVER, clean);
  else localStorage.removeItem(KEY_SERVER);
}

export function getAuthToken(): string {
  return localStorage.getItem(KEY_TOKEN) || '';
}

export function setAuthToken(token: string): void {
  if (token) localStorage.setItem(KEY_TOKEN, token);
  else localStorage.removeItem(KEY_TOKEN);
}

export function clearAuthToken(): void {
  localStorage.removeItem(KEY_TOKEN);
}

export function mediaUrl(path: string): string {
  const base = getServerUrl();
  const tok = getAuthToken();
  if (!base) return path;
  const sep = path.includes('?') ? '&' : '?';
  return tok ? `${base}${path}${sep}token=${encodeURIComponent(tok)}` : `${base}${path}`;
}

// Intercepte les appels fetch('/api/v1/...') pour les router vers le serveur distant avec Bearer Token
const nativeFetch = window.fetch.bind(window);
window.fetch = (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
  if (typeof input === 'string' && input.startsWith('/api/v1/')) {
    const base = getServerUrl();
    const tok = getAuthToken();
    const url = base ? `${base}${input}` : input;
    const headers = new Headers(init?.headers);
    if (tok && !headers.has('Authorization')) {
      headers.set('Authorization', `Bearer ${tok}`);
    }
    return nativeFetch(url, { ...init, headers });
  }
  return nativeFetch(input, init);
};
