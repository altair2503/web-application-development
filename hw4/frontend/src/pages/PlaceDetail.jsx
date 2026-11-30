import { useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api } from '../api.js';
import { useAuth } from '../auth.jsx';
import { ErrorBox, Loader, Stars } from '../components.jsx';
import { useApi } from '../hooks.js';

export default function PlaceDetail() {
  const { id } = useParams();
  const { user } = useAuth();
  const place = useApi(`/places/${id}`);
  const reviews = useApi(`/places/${id}/reviews`);

  const [form, setForm] = useState({ rating: '5', comment: '' });
  const [submitError, setSubmitError] = useState(null);
  const [submitting, setSubmitting] = useState(false);

  async function onSubmit(e) {
    e.preventDefault();
    setSubmitError(null);
    setSubmitting(true);
    try {
      await api(`/places/${id}/reviews`, {
        method: 'POST',
        body: { author: user.username, rating: Number(form.rating), comment: form.comment.trim() },
      });
      setForm({ rating: '5', comment: '' });
      reviews.reload();
      place.reload();
    } catch (err) {
      setSubmitError(err);
    } finally {
      setSubmitting(false);
    }
  }

  if (place.loading) return <Loader text="Loading place…" />;
  if (place.error) return <ErrorBox message={place.error} onRetry={place.reload} />;
  const p = place.data;

  return (
    <section>
      <p><Link to="/">← All places</Link></p>
      <h1>{p.name}</h1>
      <p className="meta">{p.city}{p.category ? ` · ${p.category}` : ''}{p.address ? ` · ${p.address}` : ''}</p>
      <p className="rating"><Stars value={p.avg_rating} /> {p.avg_rating ? p.avg_rating.toFixed(1) : 'no ratings'} <span className="muted">({p.reviews_count} reviews)</span></p>
      <p>{p.description}</p>

      <h2>Reviews</h2>
      {reviews.loading && <Loader text="Loading reviews…" />}
      {reviews.error && <ErrorBox message={reviews.error} onRetry={reviews.reload} />}
      {reviews.data && reviews.data.length === 0 && <p className="status">No reviews yet.</p>}
      <ul className="list">
        {(reviews.data || []).map((r) => (
          <li key={r.id} className="card">
            <strong>{r.author}</strong> <Stars value={r.rating} />
            {r.comment && <p>{r.comment}</p>}
          </li>
        ))}
      </ul>

      {user ? (
        <form onSubmit={onSubmit} className="form card">
          <h3>Leave a review</h3>
          <label>
            Rating
            <select value={form.rating} onChange={(e) => setForm({ ...form, rating: e.target.value })}>
              {[5, 4, 3, 2, 1].map((n) => <option key={n} value={n}>{n}</option>)}
            </select>
          </label>
          <label>
            Comment
            <textarea maxLength={1000} value={form.comment}
              onChange={(e) => setForm({ ...form, comment: e.target.value })} />
          </label>
          {submitError && <ErrorBox message={submitError.message} details={submitError.details} />}
          <button type="submit" disabled={submitting}>{submitting ? 'Sending…' : 'Send review'}</button>
        </form>
      ) : (
        <p className="hint"><Link to="/login" state={{ from: `/places/${id}` }}>Log in</Link> to leave a review.</p>
      )}
    </section>
  );
}
