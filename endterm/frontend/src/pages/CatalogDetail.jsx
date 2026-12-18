import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useAuth } from '../context/AuthContext.jsx';
import { useAsync } from '../hooks/useAsync.js';
import { useUrlParams } from '../hooks/useUrlParams.js';
import CatalogForm from '../components/CatalogForm.jsx';
import PlaceCard from '../components/PlaceCard.jsx';
import { ErrorBox, Loader, NotFound, Pagination } from '../components/ui.jsx';
import { KINDS } from './catalogKinds.js';
import { PLACE_SORTS } from '../constants.js';

const DEFAULTS = { sort: 'rating', page: '1' };
const PAGE_SIZE = 9;

// /cities/:id and /categories/:id: one city or category with its places. Owner can edit or delete it.
export default function CatalogDetail({ kind: kindName }) {
  const kind = KINDS[kindName];
  const { id } = useParams();
  const { user } = useAuth();
  const navigate = useNavigate();
  const item = useAsync(() => kind.service.get(id), [kindName, id]);

  const { params, page, update } = useUrlParams(DEFAULTS);
  const query = { ...params, page, limit: PAGE_SIZE };
  const places = useAsync(() => kind.service.places(id, query), [kindName, id, JSON.stringify(query)]);

  const [editing, setEditing] = useState(false);
  const [actionError, setActionError] = useState(null);

  async function save(data) {
    await kind.service.update(id, data);
    setEditing(false);
    item.reload();
  }

  async function remove() {
    if (!window.confirm(`Delete the ${kind.noun} “${item.data.name}”?`)) return;
    setActionError(null);
    try {
      await kind.service.remove(id);
      navigate(kind.path, { replace: true });
    } catch (err) {
      setActionError(err); // e.g. 409: a city that still has places
    }
  }

  if (item.loading && !item.data) return <Loader text={`Loading ${kind.noun}…`} />;
  if (item.status === 404) return <NotFound title="Not found" to={kind.path} linkText={`Back to all ${kind.title.toLowerCase()}`} />;
  if (item.error) return <ErrorBox message={item.error} onRetry={item.reload} />;

  const c = item.data;
  const mine = Boolean(user) && c.owner_id === user.id;
  const list = places.data ? places.data.data : [];

  return (
    <section>
      <p><Link to={kind.path}>← All {kind.title.toLowerCase()}</Link></p>

      {editing ? (
        <div className="card">
          <h2>Edit {kind.noun}</h2>
          <CatalogForm kind={kind} item={c} onSubmit={save} onCancel={() => setEditing(false)} />
        </div>
      ) : (
        <div className="card">
          <div className="title-row">
            <h1>{c.name}{c.country ? <span className="muted"> · {c.country}</span> : null}</h1>
            {mine && (
              <div className="row">
                <button type="button" className="secondary small" onClick={() => setEditing(true)}>Edit</button>
                <button type="button" className="danger small" onClick={remove}>Delete</button>
              </div>
            )}
          </div>
          <p>{c.description || <span className="muted">No description.</span>}</p>
          <p className="meta">
            {c.places_count} {c.places_count === 1 ? 'place' : 'places'}
            {' · '}
            {mine ? 'Added by you' : c.owner_id ? 'Added by another user' : 'Curated'}
          </p>
          {actionError && <ErrorBox message={actionError.message} details={actionError.details} />}
        </div>
      )}

      <div className="title-row">
        <h2>Places in {c.name}</h2>
        <select aria-label="Sort places" value={params.sort} onChange={(e) => update({ sort: e.target.value })}>
          {PLACE_SORTS.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </select>
      </div>
      {places.loading && !places.data && <Loader text="Loading places…" />}
      {places.error && <ErrorBox message={places.error} onRetry={places.reload} />}
      {places.data && list.length === 0 && <p className="status">No places here yet.</p>}
      <ul className={`grid${places.loading ? ' busy' : ''}`}>
        {list.map((p) => <PlaceCard key={p.id} place={p} />)}
      </ul>
      <Pagination meta={places.data && places.data.meta} onPage={(n) => update({ page: String(n) })} />
    </section>
  );
}
