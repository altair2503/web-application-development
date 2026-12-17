import { useState } from 'react';
import { Link, Navigate, useNavigate, useSearchParams } from 'react-router-dom';
import { useAuth } from '../context/AuthContext.jsx';
import { ErrorBox } from '../components/ui.jsx';
import { safeNext } from '../components/RequireAuth.jsx';

export default function Signup() {
  const { token, signup } = useAuth();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const next = safeNext(searchParams.get('next'));
  const [form, setForm] = useState({ username: '', password: '', confirm: '' });
  const [error, setError] = useState(null);
  const [submitting, setSubmitting] = useState(false);

  if (token) return <Navigate to={next} replace />;

  async function onSubmit(e) {
    e.preventDefault();
    setError(null);
    if (form.password !== form.confirm) {
      setError({ message: 'Passwords do not match.' });
      return;
    }
    setSubmitting(true);
    try {
      await signup(form.username.trim(), form.password);
      navigate(next, { replace: true });
    } catch (err) {
      setError(err);
      setSubmitting(false);
    }
  }

  return (
    <section className="narrow card">
      <h1>Create an account</h1>
      <form onSubmit={onSubmit} className="form">
        <label>
          Username
          <input autoComplete="username" required minLength={3} maxLength={30} value={form.username}
            onChange={(e) => setForm({ ...form, username: e.target.value })} />
          <small>3–30 characters: letters, digits or underscore.</small>
        </label>
        <label>
          Password
          <input type="password" autoComplete="new-password" required minLength={8} value={form.password}
            onChange={(e) => setForm({ ...form, password: e.target.value })} />
          <small>At least 8 characters.</small>
        </label>
        <label>
          Repeat password
          <input type="password" autoComplete="new-password" required minLength={8} value={form.confirm}
            onChange={(e) => setForm({ ...form, confirm: e.target.value })} />
        </label>
        {error && <ErrorBox message={error.message} details={error.details} />}
        <button type="submit" disabled={submitting}>{submitting ? 'Creating…' : 'Sign up'}</button>
      </form>
      <p>Already registered? <Link to={`/login${searchParams.get('next') ? `?next=${encodeURIComponent(next)}` : ''}`}>Log in</Link></p>
    </section>
  );
}
