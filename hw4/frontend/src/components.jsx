import { Navigate, useLocation } from 'react-router-dom';
import { useAuth } from './auth.jsx';

export function Loader({ text = 'Loading…' }) {
  return <p className="status" role="status">{text}</p>;
}

// Shows an API error; validation details (field -> problem) are listed under it.
export function ErrorBox({ message, details, onRetry }) {
  const fields = Object.entries(details || {});
  return (
    <div className="error" role="alert">
      <p>{message}</p>
      {fields.length > 0 && (
        <ul>
          {fields.map(([field, problem]) => (
            <li key={field}>
              <strong>{field}</strong> {problem}
            </li>
          ))}
        </ul>
      )}
      {onRetry && (
        <button type="button" className="secondary" onClick={onRetry}>
          Try again
        </button>
      )}
    </div>
  );
}

export function Stars({ value }) {
  const rounded = Math.round(value || 0);
  return (
    <span className="stars" aria-label={`rating ${value || 0} of 5`}>
      {'★'.repeat(rounded)}
      {'☆'.repeat(5 - rounded)}
    </span>
  );
}

// Protected route: anonymous visitors go to /login and come back afterwards.
export function RequireAuth({ children }) {
  const { token, user, loadingUser, profileError } = useAuth();
  const location = useLocation();

  if (!token) return <Navigate to="/login" replace state={{ from: location.pathname }} />;
  if (!user) {
    return loadingUser ? <Loader /> : <ErrorBox message={profileError || 'Could not load your account.'} />;
  }
  return children;
}
