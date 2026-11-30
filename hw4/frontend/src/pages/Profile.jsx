import { useState } from 'react';
import { api } from '../api.js';
import { useAuth } from '../auth.jsx';
import { ErrorBox } from '../components.jsx';
import { useApi } from '../hooks.js';

function ProfileForm({ user, onSaved }) {
  const cities = useApi('/cities');
  const [form, setForm] = useState({
    username: user.username,
    bio: user.bio,
    favorite_city_id: user.favorite_city_id ? String(user.favorite_city_id) : '',
  });
  const [status, setStatus] = useState(null);
  const [error, setError] = useState(null);
  const [saving, setSaving] = useState(false);

  async function onSubmit(e) {
    e.preventDefault();
    setStatus(null);
    setError(null);
    setSaving(true);
    try {
      const updated = await api('/me', {
        method: 'PATCH',
        body: {
          username: form.username.trim(),
          bio: form.bio.trim(),
          favorite_city_id: form.favorite_city_id ? Number(form.favorite_city_id) : null,
        },
      });
      onSaved(updated);
      setStatus('Profile updated.');
    } catch (err) {
      setError(err);
    } finally {
      setSaving(false);
    }
  }

  return (
    <form onSubmit={onSubmit} className="form card">
      <h2>Edit profile</h2>
      <label>
        Username
        <input required value={form.username} onChange={(e) => setForm({ ...form, username: e.target.value })} />
      </label>
      <label>
        Bio
        <textarea maxLength={500} value={form.bio} onChange={(e) => setForm({ ...form, bio: e.target.value })} />
      </label>
      <label>
        Favourite city
        <select value={form.favorite_city_id} onChange={(e) => setForm({ ...form, favorite_city_id: e.target.value })}>
          <option value="">— none —</option>
          {(cities.data || []).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
      </label>
      {cities.error && <ErrorBox message={cities.error} onRetry={cities.reload} />}
      {status && <p className="success">{status}</p>}
      {error && <ErrorBox message={error.message} details={error.details} />}
      <button type="submit" disabled={saving}>{saving ? 'Saving…' : 'Save profile'}</button>
    </form>
  );
}

function PasswordForm() {
  const empty = { current_password: '', new_password: '', confirm: '' };
  const [form, setForm] = useState(empty);
  const [status, setStatus] = useState(null);
  const [error, setError] = useState(null);
  const [saving, setSaving] = useState(false);

  async function onSubmit(e) {
    e.preventDefault();
    setStatus(null);
    setError(null);
    if (form.new_password !== form.confirm) {
      setError({ message: 'Passwords do not match.' });
      return;
    }
    setSaving(true);
    try {
      await api('/me/password', {
        method: 'PUT',
        body: { current_password: form.current_password, new_password: form.new_password },
      });
      setForm(empty);
      setStatus('Password changed.');
    } catch (err) {
      setError(err);
    } finally {
      setSaving(false);
    }
  }

  return (
    <form onSubmit={onSubmit} className="form card">
      <h2>Change password</h2>
      <label>
        Current password
        <input type="password" autoComplete="current-password" required value={form.current_password}
          onChange={(e) => setForm({ ...form, current_password: e.target.value })} />
      </label>
      <label>
        New password
        <input type="password" autoComplete="new-password" required minLength={8} value={form.new_password}
          onChange={(e) => setForm({ ...form, new_password: e.target.value })} />
      </label>
      <label>
        Repeat new password
        <input type="password" autoComplete="new-password" required minLength={8} value={form.confirm}
          onChange={(e) => setForm({ ...form, confirm: e.target.value })} />
      </label>
      {status && <p className="success">{status}</p>}
      {error && <ErrorBox message={error.message} details={error.details} />}
      <button type="submit" disabled={saving}>{saving ? 'Saving…' : 'Change password'}</button>
    </form>
  );
}

export default function Profile() {
  const { user, setUser } = useAuth();
  return (
    <section>
      <h1>Profile</h1>
      <div className="card">
        <p><strong>Username:</strong> {user.username}</p>
        <p><strong>Member since:</strong> {new Date(user.created_at).toLocaleDateString()}</p>
        <p><strong>Favourite city:</strong> {user.favorite_city || '—'}</p>
        <p><strong>Bio:</strong> {user.bio || '—'}</p>
      </div>
      <div className="grid two">
        <ProfileForm user={user} onSaved={setUser} />
        <PasswordForm />
      </div>
    </section>
  );
}
