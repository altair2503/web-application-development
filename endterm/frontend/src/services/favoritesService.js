import { buildQuery, listAll, request } from './http.js';

export const favoritesService = {
  list: (params) => request(`/me/favorites${buildQuery(params)}`),
  listAll: (params) => listAll(favoritesService.list, params),
  get: (placeId) => request(`/me/favorites/${placeId}`),
  add: (placeId, note = '') => request('/me/favorites', { method: 'POST', body: { place_id: placeId, note } }),
  updateNote: (placeId, note) => request(`/me/favorites/${placeId}`, { method: 'PATCH', body: { note } }),
  remove: (placeId) => request(`/me/favorites/${placeId}`, { method: 'DELETE' }),
};
