import { categoriesService, citiesService } from '../services';

// Cities and categories share the list page (Catalog) and the detail page (CatalogDetail).
// `kind` selects the resource; `path` is its URL prefix, `placesParam` the filter used on /.
export const KINDS = {
  cities: {
    title: 'Cities',
    noun: 'city',
    path: '/cities',
    service: citiesService,
    placesParam: 'city',
    fields: [
      { key: 'name', label: 'Name', required: true, max: 100 },
      { key: 'country', label: 'Country', max: 100 },
      { key: 'description', label: 'Description', max: 1000, multiline: true },
    ],
  },
  categories: {
    title: 'Categories',
    noun: 'category',
    path: '/categories',
    service: categoriesService,
    placesParam: 'category',
    fields: [
      { key: 'name', label: 'Name', required: true, max: 50 },
      { key: 'description', label: 'Description', max: 500, multiline: true },
    ],
  },
};
