import { buildQuery, listAll, request } from './http.js';

// Cities and categories have the same shape of API, so one factory serves both.
function resource(base) {
  const list = (params) => request(`${base}${buildQuery(params)}`);
  return {
    list,
    listAll: (params) => listAll(list, params),
    get: (id) => request(`${base}/${id}`),
    places: (id, params) => request(`${base}/${id}/places${buildQuery(params)}`), // params as in placesService.list
    create: (data) => request(base, { method: 'POST', body: data }),
    update: (id, data) => request(`${base}/${id}`, { method: 'PATCH', body: data }),
    remove: (id) => request(`${base}/${id}`, { method: 'DELETE' }),
  };
}

export const citiesService = resource('/cities');
export const categoriesService = resource('/categories');
