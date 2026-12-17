import { Navigate, useLocation } from 'react-router-dom';
import { useAuth } from '../context/AuthContext.jsx';
import { ErrorBox, Loader } from './ui.jsx';

// Protected route: guests are sent to /login?next=<this page> and come back after signing in.
export default function RequireAuth({ children }) {
  const { token, user, loadingUser, profileError } = useAuth();
  const location = useLocation();

  if (!token) {
    const next = encodeURIComponent(location.pathname + location.search);
    return <Navigate to={`/login?next=${next}`} replace />;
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
