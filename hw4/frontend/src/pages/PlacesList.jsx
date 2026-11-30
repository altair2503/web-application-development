import { useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../api.js';
import { useAuth } from '../auth.jsx';
import { ErrorBox, Loader, PlacePhoto, Stars } from '../components.jsx';
import { useApi } from '../hooks.js';

export default function PlacesList() {
  const { token } = useAuth();
  const places = useApi('/places');
  // Favourites are only loaded for signed-in users; they decide the Save / Saved button.
  const favorites = useApi(token ? '/me/favorites' : null);
  const [pendingId, setPendingId] = useState(null);
  const [actionError, setActionError] = useState(null);

  const savedIds = new Set((favorites.data || []).map((f) => f.id));

  async function toggleSaved(placeId) {
    setActionError(null);
    setPendingId(placeId);
    try {
      if (savedIds.has(placeId)) {
        await api(`/me/favorites/${placeId}`, { method: 'DELETE' });
      } else {
        await api('/me/favorites', { method: 'POST', body: { place_id: placeId } });
      }
      favorites.reload();
    } catch (err) {
      setActionError(err);
    } finally {
      setPendingId(null);
    }
  }

  return (
    <section>
      <h1>Places to visit</h1>
      {actionError && <ErrorBox message={actionError.message} details={actionError.details} />}
      {places.loading && <Loader text="Loading places…" />}
      {places.error && <ErrorBox message={places.error} onRetry={places.reload} />}
      {places.data && places.data.length === 0 && <p className="status">No places yet.</p>}
      <ul className="grid">
        {(places.data || []).map((p) => (
          <li key={p.id} className="card">
            <Link to={`/places/${p.id}`}><PlacePhoto place={p} /></Link>
            <h2><Link to={`/places/${p.id}`}>{p.name}</Link></h2>
            <p className="meta">{p.city}{p.category ? ` · ${p.category}` : ''}</p>
            <p className="rating">
              <Stars value={p.avg_rating} /> {p.avg_rating ? p.avg_rating.toFixed(1) : 'no ratings'}
              <span className="muted"> ({p.reviews_count})</span>
            </p>
            <p>{p.description}</p>
            {token && (
              <button
                type="button"
                className={savedIds.has(p.id) ? 'secondary' : ''}
                disabled={pendingId === p.id || favorites.loading}
                onClick={() => toggleSaved(p.id)}
              >
                {savedIds.has(p.id) ? '★ Saved' : '☆ Save to favorites'}
              </button>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
