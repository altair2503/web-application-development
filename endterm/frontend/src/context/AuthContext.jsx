import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { authService, setSessionExpiredHandler } from '../services';

const AuthContext = createContext(null);

// Reads the "exp" claim of a JWT. The signature is checked by the server on every request.
function tokenExpiresAt(token) {
  try {
    const base64 = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/');
    return JSON.parse(atob(base64)).exp * 1000;
  } catch {
    return 0;
  }
}

function readStoredToken() {
  const stored = authService.readToken();
  if (stored && tokenExpiresAt(stored) > Date.now()) return stored;
  authService.forgetToken();
  return null;
}

export function AuthProvider({ children }) {
  const [token, setToken] = useState(readStoredToken);
  const [user, setUser] = useState(null);
  const [loadingUser, setLoadingUser] = useState(Boolean(token));
  const [profileError, setProfileError] = useState('');

  // Forget the session locally (no server call): used after logout, expiry and 401 answers.
  const clearSession = useCallback(() => {
    authService.forgetToken();
    setToken(null);
    setUser(null);
    setProfileError('');
  }, []);

  useEffect(() => {
    setSessionExpiredHandler(clearSession);
  }, [clearSession]);

  // Sign out by itself when the token expires.
  useEffect(() => {
    if (!token) return undefined;
    const timer = setTimeout(clearSession, Math.max(tokenExpiresAt(token) - Date.now(), 0));
    return () => clearTimeout(timer);
  }, [token, clearSession]);

  // Load the signed-in user whenever there is a token (also after a page reload).
  useEffect(() => {
    if (!token) {
      setLoadingUser(false);
      return undefined;
    }
    let active = true;
    setLoadingUser(true);
    setProfileError('');
    authService
      .me()
      .then((data) => active && setUser(data))
      .catch((err) => active && err.status !== 401 && setProfileError(err.message))
      .finally(() => active && setLoadingUser(false));
    return () => {
      active = false;
    };
  }, [token]);

  const startSession = useCallback((data) => {
    authService.saveToken(data.token);
    setUser(data.user);
    setToken(data.token);
  }, []);

  const login = useCallback(
    async (username, password) => startSession(await authService.login(username, password)),
    [startSession],
  );
  const signup = useCallback(
    async (username, password) => startSession(await authService.signup(username, password)),
    [startSession],
  );

  // Revoke the token on the server first; even if that fails the user is signed out here.
  const logout = useCallback(async () => {
    try {
      await authService.logout();
    } catch {
      /* the token is dropped locally either way */
    }
    clearSession();
  }, [clearSession]);

  const value = useMemo(
    () => ({ token, user, loadingUser, profileError, login, signup, logout, clearSession, setUser }),
    [token, user, loadingUser, profileError, login, signup, logout, clearSession],
  );
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  return useContext(AuthContext);
}
