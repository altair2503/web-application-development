import { useState } from 'react';
import { Link } from 'react-router-dom';
import { favoritesService } from '../services';
import { useAsync } from '../hooks/useAsync.js';
import { useDebouncedSearch } from '../hooks/useDebouncedSearch.js';
import { useUrlParams } from '../hooks/useUrlParams.js';
import { ErrorBox, Loader, Pagination, PlacePhoto } from '../components/ui.jsx';

const DEFAULTS = { q: '', sort: 'added', page: '1' };
const PAGE_SIZE = 6;

// The signed-in user's saved places: search, sort, page, edit the personal note, remove.
export default function Favorites() {
  const { params, page, update } = useUrlParams(DEFAULTS);
  const [qText, setQText] = useDebouncedSearch(params.q, (q) => update({ q }));
  const query = { ...params, page, limit: PAGE_SIZE };
  const favorites = useAsync(() => favoritesService.list(query), [JSON.stringify(query)]);

  const [editingId, setEditingId] = useState(null);
  const [draft, setDraft] = useState('');
  const [busyId, setBusyId] = useState(null);
  const [actionError, setActionError] = useState(null);

  const list = favorites.data ? favorites.data.data : [];

  function startEdit(f) {
    setActionError(null);
    setEditingId(f.id);
    setDraft(f.note);
  }

  async function saveNote(id) {
    setBusyId(id);
    setActionError(null);
    try {
      const updated = await favoritesService.updateNote(id, draft.trim());
      favorites.setData((res) => ({ ...res, data: res.data.map((f) => (f.id === id ? updated : f)) }));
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
      await favoritesService.remove(id);
      if (list.length === 1 && page > 1) update({ page: String(page - 1) });
      else favorites.reload();
    } catch (err) {
      setActionError(err);
    } finally {
      setBusyId(null);
    }
  }

  return (
    <section>
      <h1>My favorites</h1>
      <form className="filters card" role="search" onSubmit={(e) => e.preventDefault()}>
        <input type="search" aria-label="Search favorites" placeholder="Search by place name or note…"
          value={qText} onChange={(e) => setQText(e.target.value)} />
        <select aria-label="Sort by" value={params.sort} onChange={(e) => update({ sort: e.target.value })}>
          <option value="added">Recently saved</option>
          <option value="name">Name A–Z</option>
          <option value="rating">Top rated</option>
        </select>
      </form>

      {actionError && <ErrorBox message={actionError.message} details={actionError.details} />}
      {favorites.loading && !favorites.data && <Loader text="Loading favorites…" />}
      {favorites.error && <ErrorBox message={favorites.error} onRetry={favorites.reload} />}
      {favorites.data && list.length === 0 && (
        <p className="status">
          {params.q ? 'Nothing matches your search.' : <>Nothing saved yet. <Link to="/">Browse places</Link> and press “Save to favorites”.</>}
        </p>
      )}
      <ul className="list">
        {list.map((f) => (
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
      <Pagination meta={favorites.data && favorites.data.meta} onPage={(n) => update({ page: String(n) })} />
    </section>
  );
}
