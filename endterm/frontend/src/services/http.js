// The only place that talks to fetch: adds the JWT, parses JSON errors, reports expired sessions.
// UI components never import this file; they use the services next to it.
const TOKEN_KEY = 'city_insights_token';

export const tokenStore = {
  get: () => localStorage.getItem(TOKEN_KEY),
  set: (token) => localStorage.setItem(TOKEN_KEY, token),
  clear: () => localStorage.removeItem(TOKEN_KEY),
};

export class ApiError extends Error {
  constructor(status, message, details = {}) {
    super(message);
    this.status = status;
    this.details = details;
  }
}

let onSessionExpired = () => {};
export function setSessionExpiredHandler(handler) {
  onSessionExpired = handler;
}

// {a: 1, b: '', c: null} -> "?a=1"  (empty values are left out)
export function buildQuery(params = {}) {
  const sp = new URLSearchParams();
  Object.entries(params).forEach(([key, value]) => {
    if (value !== '' && value !== null && value !== undefined) sp.set(key, String(value));
  });
  const text = sp.toString();
  return text ? `?${text}` : '';
}

const MAX_PAGE_SIZE = 100; // the largest `limit` the API accepts

// Collects every page of a list call into one array (for places such as <select> options or
// the favourites lookup). `list` is a service's list function taking { ...params, page, limit }.
export async function listAll(list, params = {}) {
  const items = [];
  let page = 1;
  let pages = 1;
  do {
    const res = await list({ ...params, page, limit: MAX_PAGE_SIZE });
    items.push(...res.data);
    pages = res.meta.pages;
    page += 1;
  } while (page <= pages);
  return items;
}

export async function request(path, { method = 'GET', body, auth = true } = {}) {
  const headers = { Accept: 'application/json' };
  const isForm = body instanceof FormData; // the browser sets the multipart Content-Type itself
  if (body !== undefined && !isForm) headers['Content-Type'] = 'application/json';
  const token = auth ? tokenStore.get() : null;
  if (token) headers.Authorization = `Bearer ${token}`;

  let res;
  try {
    res = await fetch(`/api${path}`, {
      method,
      headers,
      body: body === undefined || isForm ? body : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, 'Cannot reach the server. Check your connection and try again.');
  }

  if (res.status === 204) return null;
  const data = await res.json().catch(() => null);

  if (!res.ok) {
    // The server rejected our token (expired, revoked or account deleted): sign out.
    if (res.status === 401 && token) onSessionExpired();
    throw new ApiError(res.status, data?.error || `Request failed (HTTP ${res.status})`, data?.details);
  }
  return data;
}
