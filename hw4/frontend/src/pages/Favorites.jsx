import { useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../api.js';
import { ErrorBox, Loader, PlacePhoto } from '../components.jsx';
import { useApi } from '../hooks.js';

// The signed-in user's saved places: list, edit the personal note, remove.
export default function Favorites() {
  const favorites = useApi('/me/favorites');
  const [editingId, setEditingId] = useState(null);
  const [draft, setDraft] = useState('');
  const [busyId, setBusyId] = useState(null);
  const [actionError, setActionError] = useState(null);

  function startEdit(f) {
    setActionError(null);
    setEditingId(f.id);
    setDraft(f.note);
  }

  async function saveNote(id) {
    setBusyId(id);
    setActionError(null);
    try {
      const updated = await api(`/me/favorites/${id}`, { method: 'PATCH', body: { note: draft.trim() } });
      favorites.setData((list) => list.map((f) => (f.id === id ? updated : f)));
      setEditingId(null);
    } catch (err) {
      setActionError(err);
    } finally {
      setBusyId(null);
    }
  }

  async function remove(id) {
    setBusyId(id);
    setActionError(null);
    try {
      await api(`/me/favorites/${id}`, { method: 'DELETE' });
      favorites.setData((list) => list.filter((f) => f.id !== id));
    } catch (err) {
      setActionError(err);
    } finally {
      setBusyId(null);
    }
  }

  return (
    <section>
      <h1>My favorites</h1>
      {actionError && <ErrorBox message={actionError.message} details={actionError.details} />}
      {favorites.loading && <Loader text="Loading favorites…" />}
      {favorites.error && <ErrorBox message={favorites.error} onRetry={favorites.reload} />}
      {favorites.data && favorites.data.length === 0 && (
        <p className="status">Nothing saved yet. <Link to="/">Browse places</Link> and press “Save to favorites”.</p>
      )}
      <ul className="list">
        {(favorites.data || []).map((f) => (
          <li key={f.id} className="card fav">
            <PlacePhoto place={f} size="thumb" />
            <div className="fav-body">
            <h2><Link to={`/places/${f.id}`}>{f.name}</Link></h2>
            <p className="meta">{f.city}{f.category ? ` · ${f.category}` : ''}</p>
            {editingId === f.id ? (
              <div className="form">
                <textarea maxLength={500} value={draft} onChange={(e) => setDraft(e.target.value)} placeholder="Your note" />
                <div className="row">
                  <button type="button" disabled={busyId === f.id} onClick={() => saveNote(f.id)}>Save note</button>
                  <button type="button" className="secondary" onClick={() => setEditingId(null)}>Cancel</button>
                </div>
              </div>
            ) : (
              <>
                <p>{f.note || <span className="muted">No note</span>}</p>
                <div className="row">
                  <button type="button" className="secondary" disabled={busyId === f.id} onClick={() => startEdit(f)}>Edit note</button>
                  <button type="button" className="danger" disabled={busyId === f.id} onClick={() => remove(f.id)}>Remove</button>
                </div>
              </>
            )}
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}
