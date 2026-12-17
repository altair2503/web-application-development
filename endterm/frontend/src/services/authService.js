import { request, tokenStore } from './http.js';

export const authService = {
  login: (username, password) => request('/auth/login', { method: 'POST', body: { username, password }, auth: false }),
  signup: (username, password) => request('/auth/signup', { method: 'POST', body: { username, password }, auth: false }),
  // Revokes the token on the server; the caller then forgets it locally.
  logout: () => request('/auth/logout', { method: 'POST' }),
  me: () => request('/me'),
  saveToken: (token) => tokenStore.set(token),
  readToken: () => tokenStore.get(),
  forgetToken: () => tokenStore.clear(),
};
