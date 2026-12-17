import { request } from './http.js';

export const profileService = {
  update: (data) => request('/me', { method: 'PATCH', body: data }),
  changePassword: (current_password, new_password) =>
    request('/me/password', { method: 'PUT', body: { current_password, new_password } }),
  deleteAccount: () => request('/me', { method: 'DELETE' }),
};
