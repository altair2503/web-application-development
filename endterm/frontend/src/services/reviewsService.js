import { buildQuery, request } from './http.js';

// params: { q, rating, user_id, sort, order, page, limit }
export const reviewsService = {
  list: (placeId, params) => request(`/places/${placeId}/reviews${buildQuery(params)}`),
  create: (placeId, data) => request(`/places/${placeId}/reviews`, { method: 'POST', body: data }),
  get: (id) => request(`/reviews/${id}`),
  update: (id, data) => request(`/reviews/${id}`, { method: 'PATCH', body: data }),
  remove: (id) => request(`/reviews/${id}`, { method: 'DELETE' }),
};
