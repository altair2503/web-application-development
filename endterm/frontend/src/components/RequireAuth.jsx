import { Navigate, useLocation } from 'react-router-dom';
import { useAuth } from '../context/AuthContext.jsx';
import { ErrorBox, Loader } from './ui.jsx';

// Protected route: guests are sent to /login?next=<this page> and come back after signing in.
export default function RequireAuth({ children }) {
  const { token, user, loadingUser, profileError } = useAuth();
  const location = useLocation();

  if (!token) {
    return <Navigate to={withNext('/login', location.pathname + location.search)} replace />;
  }
  if (!user) {
    return loadingUser ? <Loader /> : <ErrorBox message={profileError || 'Could not load your account.'} />;
  }
  return children;
}

// Only same-site paths are allowed as a redirect target.
export function safeNext(raw) {
  return raw && raw.startsWith('/') && !raw.startsWith('//') ? raw : '/';
}

// "/login" + "/places/1" -> "/login?next=%2Fplaces%2F1"; without a target the path is returned as is.
export function withNext(path, next) {
  return next ? `${path}?next=${encodeURIComponent(next)}` : path;
}
