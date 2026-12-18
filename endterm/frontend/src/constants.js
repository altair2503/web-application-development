// Options and limits shared by several pages. Values must match the API (see API.md).

// [value, label] pairs for the place sort selects.
export const PLACE_SORTS = [
  ['rating', 'Top rated'],
  ['reviews', 'Most reviewed'],
  ['name', 'Name A–Z'],
  ['newest', 'Newest'],
];

// Star ratings, highest first.
export const RATINGS = [5, 4, 3, 2, 1];

// Photo uploads: the same limits the API enforces.
export const PHOTO_TYPES = ['image/jpeg', 'image/png', 'image/webp'];
export const MAX_PHOTO_BYTES = 5 * 1024 * 1024;
