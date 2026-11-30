import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { api, setSessionExpiredHandler, tokenStore } from './api.js';

const AuthContext = createContext(null);

// Reads the "exp" claim of a JWT. The signature is checked by the server on every request.
export function tokenExpiresAt(token) {
  try {
    const base64 = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/');
    return JSON.parse(atob(base64)).exp * 1000;
  } catch {
    return 0;
  }
}

function readStoredToken() {
  const stored = tokenStore.get();
  if (stored && tokenExpiresAt(stored) > Date.now()) return stored;
  tokenStore.clear();
  return null;
}

export function AuthProvider({ children }) {
  const [token, setToken] = useState(readStoredToken);
  const [user, setUser] = useState(null);
  const [loadingUser, setLoadingUser] = useState(Boolean(token));
  const [profileError, setProfileError] = useState('');

  const logout = useCallback(() => {
    tokenStore.clear();
    setToken(null);
    setUser(null);
    setProfileError('');
  }, []);

  useEffect(() => {
    setSessionExpiredHandler(logout);
  }, [logout]);

  // Sign out by itself when the token expires.
  useEffect(() => {
    if (!token) return undefined;
    const timer = setTimeout(logout, Math.max(tokenExpiresAt(token) - Date.now(), 0));
    return () => clearTimeout(timer);
  }, [token, logout]);

  // Load the signed-in user whenever there is a token.
  useEffect(() => {
    if (!token) {
      setLoadingUser(false);
      return undefined;
    }
    let active = true;
    setLoadingUser(true);
    setProfileError('');
    api('/me')
      .then((data) => active && setUser(data))
      .catch((err) => active && err.status !== 401 && setProfileError(err.message))
      .finally(() => active && setLoadingUser(false));
    return () => {
      active = false;
    };
  }, [token]);

  const startSession = useCallback((data) => {
    tokenStore.set(data.token);
    setUser(data.user);
    setToken(data.token);
  }, []);

  const login = useCallback(
    async (username, password) =>
      startSession(await api('/auth/login', { method: 'POST', body: { username, password }, auth: false })),
    [startSession],
  );

  const signup = useCallback(
    async (username, password) =>
      startSession(await api('/auth/signup', { method: 'POST', body: { username, password }, auth: false })),
    [startSession],
  );

  const value = useMemo(
    () => ({ token, user, loadingUser, profileError, login, signup, logout, setUser }),
    [token, user, loadingUser, profileError, login, signup, logout],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  return useContext(AuthContext);
}
