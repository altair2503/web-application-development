import { useState } from 'react';
import { Link } from 'react-router-dom';
import { useAuth } from '../context/AuthContext.jsx';
import { categoriesService, citiesService, favoritesService, placesService } from '../services';
import { useAsync } from '../hooks/useAsync.js';
import { useDebouncedSearch } from '../hooks/useDebouncedSearch.js';
import { useUrlParams } from '../hooks/useUrlParams.js';
import PlaceCard from '../components/PlaceCard.jsx';
import { ErrorBox, Loader, Pagination } from '../components/ui.jsx';
import { PLACE_SORTS } from '../constants.js';

const DEFAULTS = { q: '', city: '', category: '', min_rating: '', sort: 'rating', page: '1' };
const PAGE_SIZE = 9;

// Public catalogue of places (search, filters, sorting, pagination — all kept in the URL).
// With `mine` it shows only the signed-in user's own places, with edit and delete buttons.
export default function PlacesList({ mine = false }) {
  const { token } = useAuth();
  const { params, page, update } = useUrlParams(DEFAULTS);
  const [qText, setQText] = useDebouncedSearch(params.q, (q) => update({ q }));

  const cities = useAsync(() => citiesService.listAll({ sort: 'name' }), []);
  const categories = useAsync(() => categoriesService.listAll({ sort: 'name' }), []);

  const query = { ...params, page, limit: PAGE_SIZE };
  const places = useAsync(
    () => (mine ? placesService.mine(query) : placesService.list(query)),
    [mine, JSON.stringify(query)],
  );
  // Favourites decide the Save / Saved button; only signed-in users have them. All pages are loaded,
  // so the button is right for every place, not just the first 100 favourites.
  const favorites = useAsync(() => favoritesService.listAll(), [token], Boolean(token) && !mine);

  const [pendingId, setPendingId] = useState(null);
  const [actionError, setActionError] = useState(null);
  const savedIds = new Set((favorites.data || []).map((f) => f.id));

  async function toggleSaved(placeId) {
    setActionError(null);
    setPendingId(placeId);
    try {
      if (savedIds.has(placeId)) await favoritesService.remove(placeId);
      else await favoritesService.add(placeId);
      favorites.reload();
    } catch (err) {
      if (err.status === 409) favorites.reload(); // already saved elsewhere
      else setActionError(err);
    } finally {
      setPendingId(null);
    }
  }

  async function removePlace(place) {
    if (!window.confirm(`Delete “${place.name}” with all its reviews?`)) return;
    setActionError(null);
    setPendingId(place.id);
    try {
      await placesService.remove(place.id);
      if (places.data.data.length === 1 && page > 1) update({ page: String(page - 1) });
      else places.reload();
    } catch (err) {
      setActionError(err);
    } finally {
      setPendingId(null);
    }
  }

  function actionsFor(p) {
    if (mine) {
      return (
        <div className="row">
          <Link to={`/places/${p.id}/edit`} className="button secondary small">Edit</Link>
          <button type="button" className="danger small" disabled={pendingId === p.id} onClick={() => removePlace(p)}>Delete</button>
        </div>
      );
    }
    if (!token) return null;
    return (
      <button type="button" className={savedIds.has(p.id) ? 'secondary' : ''}
        disabled={pendingId === p.id || favorites.loading} onClick={() => toggleSaved(p.id)}>
        {savedIds.has(p.id) ? '★ Saved' : '☆ Save to favorites'}
      </button>
    );
  }

  const list = places.data ? places.data.data : [];
  const filtered = Boolean(params.q || params.city || params.category || params.min_rating);

  return (
    <section>
      <div className="title-row">
        <h1>{mine ? 'My places' : 'Places to visit'}</h1>
        {mine && <Link to="/places/new" className="button">+ Add place</Link>}
      </div>

      <form className="filters card" role="search" onSubmit={(e) => e.preventDefault()}>
        <input type="search" aria-label="Search places" placeholder="Search by name, description or address…"
          value={qText} onChange={(e) => setQText(e.target.value)} />
        <select aria-label="City" value={params.city} onChange={(e) => update({ city: e.target.value })}>
          <option value="">All cities</option>
          {(cities.data || []).map((c) => <option key={c.id} value={c.name}>{c.name}</option>)}
        </select>
        <select aria-label="Category" value={params.category} onChange={(e) => update({ category: e.target.value })}>
          <option value="">All categories</option>
          {(categories.data || []).map((c) => <option key={c.id} value={c.name}>{c.name}</option>)}
        </select>
        <select aria-label="Minimum rating" value={params.min_rating} onChange={(e) => update({ min_rating: e.target.value })}>
          <option value="">Any rating</option>
          <option value="3">3★ and up</option>
          <option value="4">4★ and up</option>
          <option value="4.5">4.5★ and up</option>
        </select>
        <select aria-label="Sort by" value={params.sort} onChange={(e) => update({ sort: e.target.value })}>
          {PLACE_SORTS.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </select>
        {filtered && (
          <button type="button" className="secondary" onClick={() => update({ q: '', city: '', category: '', min_rating: '' })}>Clear</button>
        )}
      </form>

      {actionError && <ErrorBox message={actionError.message} details={actionError.details} />}
      {places.loading && !places.data && <Loader text="Loading places…" />}
      {places.error && <ErrorBox message={places.error} onRetry={places.reload} />}
      {places.data && list.length === 0 && (
        <p className="status">
          {page > 1 ? (
            <>This page has no places. <button type="button" className="secondary small" onClick={() => update({ page: '1' })}>Back to first page</button></>
          ) : filtered ? 'No places match these filters.' : mine ? <>You have not added any places yet. <Link to="/places/new">Add the first one</Link>.</> : 'No places yet.'}
        </p>
      )}
      <ul className={`grid${places.loading ? ' busy' : ''}`}>
        {list.map((p) => <PlaceCard key={p.id} place={p} actions={actionsFor(p)} />)}
      </ul>
      <Pagination meta={places.data && places.data.meta} onPage={(n) => update({ page: String(n) })} />
    </section>
  );
}
