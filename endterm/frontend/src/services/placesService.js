import { buildQuery, request } from './http.js';

// params: { q, city, category, min_rating, sort, order, page, limit }
export const placesService = {
  list: (params) => request(`/places${buildQuery(params)}`),
  mine: (params) => request(`/me/places${buildQuery(params)}`),
  get: (id) => request(`/places/${id}`),
  create: (data) => request('/places', { method: 'POST', body: data }),
  update: (id, data) => request(`/places/${id}`, { method: 'PATCH', body: data }),
  remove: (id) => request(`/places/${id}`, { method: 'DELETE' }),
  uploadPhoto: (id, file) => {
    const body = new FormData();
    body.append('photo', file);
    return request(`/places/${id}/photo`, { method: 'PUT', body });
  },
  removePhoto: (id) => request(`/places/${id}/photo`, { method: 'DELETE' }),
};
