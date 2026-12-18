import { useState } from 'react';
import { Link, useLocation } from 'react-router-dom';
import { useAuth } from '../context/AuthContext.jsx';
import { reviewsService } from '../services';
import { useAsync } from '../hooks/useAsync.js';
import { useUrlParams } from '../hooks/useUrlParams.js';
import { ErrorBox, Loader, Pagination, Stars } from './ui.jsx';
import { RATINGS } from '../constants.js';
import { withNext } from './RequireAuth.jsx';

// Reviews list state lives in the URL with an "r" prefix: ?rsort=rating&rrating=5&rpage=2
const DEFAULTS = { sort: 'newest', rating: '', page: '1' };
const PAGE_SIZE = 5;

function ReviewForm({ initial, submitLabel, onSubmit, onCancel }) {
  const [form, setForm] = useState({ rating: String(initial?.rating || 5), comment: initial?.comment || '' });
  const [error, setError] = useState(null);
  const [busy, setBusy] = useState(false);

  async function submit(e) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      await onSubmit({ rating: Number(form.rating), comment: form.comment.trim() });
    } catch (err) {
      setError(err);
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} className="form">
      <label>
        Rating
        <select value={form.rating} onChange={(e) => setForm({ ...form, rating: e.target.value })}>
          {RATINGS.map((n) => <option key={n} value={n}>{n} ★</option>)}
        </select>
      </label>
      <label>
        Comment
        <textarea maxLength={1000} value={form.comment} onChange={(e) => setForm({ ...form, comment: e.target.value })} />
      </label>
      {error && <ErrorBox message={error.message} details={error.details} />}
      <div className="row">
        <button type="submit" disabled={busy}>{busy ? 'Saving…' : submitLabel}</button>
        {onCancel && <button type="button" className="secondary" onClick={onCancel}>Cancel</button>}
      </div>
    </form>
  );
}

export default function ReviewsSection({ placeId, onChanged }) {
  const { user } = useAuth();
  const location = useLocation();
  const { params, page, update } = useUrlParams(DEFAULTS, 'r');

  const query = { sort: params.sort, rating: params.rating, page, limit: PAGE_SIZE };
  const reviews = useAsync(() => reviewsService.list(placeId, query), [placeId, JSON.stringify(query)]);
  const mine = useAsync(() => reviewsService.list(placeId, { user_id: user.id, limit: 1 }), [placeId, user && user.id], Boolean(user));

  const [editing, setEditing] = useState(null); // the freshly loaded review while it is being edited
  const [actionError, setActionError] = useState(null);

  const myReview = mine.data && mine.data.data[0];
  const list = reviews.data ? reviews.data.data : [];

  function refresh() {
    reviews.reload();
    mine.reload();
    onChanged();
  }

  async function create(data) {
    await reviewsService.create(placeId, data);
    refresh();
  }
  // Load the latest copy before editing, so the form never starts from stale data.
  async function startEdit() {
    setActionError(null);
    try {
      setEditing(await reviewsService.get(myReview.id));
    } catch (err) {
      setActionError(err);
    }
  }
  async function save(data) {
    await reviewsService.update(editing.id, data);
    setEditing(null);
    refresh();
  }
  async function remove() {
    if (!window.confirm('Delete your review?')) return;
    setActionError(null);
    try {
      await reviewsService.remove(myReview.id);
      refresh();
    } catch (err) {
      setActionError(err);
    }
  }

  return (
    <div className="reviews">
      <div className="title-row">
        <h2>Reviews</h2>
        <div className="row">
          <select aria-label="Filter by rating" value={params.rating} onChange={(e) => update({ rating: e.target.value })}>
            <option value="">All ratings</option>
            {RATINGS.map((n) => <option key={n} value={n}>{n} ★ only</option>)}
          </select>
          <select aria-label="Sort reviews" value={params.sort} onChange={(e) => update({ sort: e.target.value })}>
            <option value="newest">Newest first</option>
            <option value="rating">Highest rated</option>
          </select>
        </div>
      </div>

      {reviews.loading && !reviews.data && <Loader text="Loading reviews…" />}
      {reviews.error && <ErrorBox message={reviews.error} onRetry={reviews.reload} />}
      {reviews.data && list.length === 0 && <p className="status">{params.rating ? 'No reviews with this rating.' : 'No reviews yet.'}</p>}
      <ul className="list">
        {list.map((r) => (
          <li key={r.id} className="card">
            <strong>{r.author}</strong>{user && r.user_id === user.id && <span className="badge">you</span>} <Stars value={r.rating} />
            <span className="muted"> · {new Date(r.created_at).toLocaleDateString()}</span>
            {r.comment && <p>{r.comment}</p>}
          </li>
        ))}
      </ul>
      <Pagination meta={reviews.data && reviews.data.meta} onPage={(n) => update({ page: String(n) })} />

      {!user && (
        <p className="hint"><Link to={withNext('/login', location.pathname + location.search)}>Log in</Link> to leave a review.</p>
      )}
      {user && mine.loading && !mine.data && <Loader />}
      {user && mine.data && (
        <div className="card">
          {!myReview && <><h3>Leave a review</h3><ReviewForm submitLabel="Send review" onSubmit={create} /></>}
          {myReview && !editing && (
            <>
              <h3>Your review</h3>
              <p><Stars value={myReview.rating} /> {myReview.comment || <span className="muted">No comment</span>}</p>
              {actionError && <ErrorBox message={actionError.message} />}
              <div className="row">
                <button type="button" className="secondary" onClick={startEdit}>Edit</button>
                <button type="button" className="danger" onClick={remove}>Delete</button>
              </div>
            </>
          )}
          {myReview && editing && (
            <>
              <h3>Edit your review</h3>
              <ReviewForm initial={editing} submitLabel="Save changes" onSubmit={save} onCancel={() => setEditing(null)} />
            </>
          )}
        </div>
      )}
    </div>
  );
}
