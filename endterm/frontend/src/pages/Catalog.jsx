import { useState } from 'react';
import { Link } from 'react-router-dom';
import { useAuth } from '../context/AuthContext.jsx';
import { useAsync } from '../hooks/useAsync.js';
import { useDebouncedSearch } from '../hooks/useDebouncedSearch.js';
import { useUrlParams } from '../hooks/useUrlParams.js';
import CatalogForm from '../components/CatalogForm.jsx';
import { ErrorBox, Loader, Pagination } from '../components/ui.jsx';
import { KINDS } from './catalogKinds.js';

const DEFAULTS = { q: '', sort: 'name', page: '1' };
const PAGE_SIZE = 8;

// Cities and categories are managed by the same page; `kind` selects the resource.
export default function Catalog({ kind: kindName }) {
  const kind = KINDS[kindName];
  const { user } = useAuth();
  const { params, page, update } = useUrlParams(DEFAULTS);
  const [qText, setQText] = useDebouncedSearch(params.q, (q) => update({ q }));
  const query = { ...params, page, limit: PAGE_SIZE };
  const items = useAsync(() => kind.service.list(query), [kindName, JSON.stringify(query)]);

  const [adding, setAdding] = useState(false);
  const [editingId, setEditingId] = useState(null);
  const [actionError, setActionError] = useState(null);

  const list = items.data ? items.data.data : [];

  async function create(data) {
    await kind.service.create(data);
    setAdding(false);
    items.reload();
  }
  async function save(id, data) {
    await kind.service.update(id, data);
    setEditingId(null);
    items.reload();
  }
  async function remove(item) {
    if (!window.confirm(`Delete the ${kind.noun} “${item.name}”?`)) return;
    setActionError(null);
    try {
      await kind.service.remove(item.id);
      if (list.length === 1 && page > 1) update({ page: String(page - 1) });
      else items.reload();
    } catch (err) {
      setActionError(err); // e.g. 409: a city that still has places
    }
  }

  return (
    <section>
      <div className="title-row">
        <h1>{kind.title}</h1>
        {user && !adding && <button type="button" onClick={() => setAdding(true)}>+ Add {kind.noun}</button>}
      </div>

      {adding && (
        <div className="card">
          <h2>New {kind.noun}</h2>
          <CatalogForm kind={kind} onSubmit={create} onCancel={() => setAdding(false)} />
        </div>
      )}

      <form className="filters card" role="search" onSubmit={(e) => e.preventDefault()}>
        <input type="search" aria-label={`Search ${kind.title.toLowerCase()}`} placeholder={`Search ${kind.title.toLowerCase()}…`}
          value={qText} onChange={(e) => setQText(e.target.value)} />
        <select aria-label="Sort by" value={params.sort} onChange={(e) => update({ sort: e.target.value })}>
          <option value="name">Name A–Z</option>
          <option value="places">Most places</option>
          <option value="newest">Newest</option>
        </select>
      </form>

      {!user && <p className="hint"><Link to="/login">Log in</Link> to add your own {kind.title.toLowerCase()}.</p>}
      {actionError && <ErrorBox message={actionError.message} details={actionError.details} />}
      {items.loading && !items.data && <Loader />}
      {items.error && <ErrorBox message={items.error} onRetry={items.reload} />}
      {items.data && list.length === 0 && <p className="status">Nothing found.</p>}
      <ul className="list">
        {list.map((item) => {
          const mine = Boolean(user) && item.owner_id === user.id;
          return (
            <li key={item.id} className="card">
              {editingId === item.id ? (
                <CatalogForm kind={kind} item={item} onSubmit={(data) => save(item.id, data)} onCancel={() => setEditingId(null)} />
              ) : (
                <>
                  <h2>
                    <Link to={`${kind.path}/${item.id}`}>{item.name}</Link>
                    {item.country ? <span className="muted"> · {item.country}</span> : null}
                  </h2>
                  {item.description && <p>{item.description}</p>}
                  <p className="meta">
                    <Link to={`/?${kind.placesParam}=${encodeURIComponent(item.name)}`}>
                      {item.places_count} {item.places_count === 1 ? 'place' : 'places'}
                    </Link>
                  </p>
                  {mine && (
                    <div className="row">
                      <button type="button" className="secondary small" onClick={() => setEditingId(item.id)}>Edit</button>
                      <button type="button" className="danger small" onClick={() => remove(item)}>Delete</button>
                    </div>
                  )}
                </>
              )}
            </li>
          );
        })}
      </ul>
      <Pagination meta={items.data && items.data.meta} onPage={(n) => update({ page: String(n) })} />
    </section>
  );
}
