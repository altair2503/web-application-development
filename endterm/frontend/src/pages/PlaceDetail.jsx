import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useAuth } from '../context/AuthContext.jsx';
import { favoritesService, placesService } from '../services';
import { useAsync } from '../hooks/useAsync.js';
import { ErrorBox, Loader, PlacePhoto, Stars } from '../components/ui.jsx';
import ReviewsSection from '../components/ReviewsSection.jsx';

export default function PlaceDetail() {
  const { id } = useParams();
  const { user } = useAuth();
  const navigate = useNavigate();
  const place = useAsync(() => placesService.get(id), [id]);
  // 404 from the favourites endpoint just means "not saved".
  const saved = useAsync(
    () => favoritesService.get(id).then(() => true, (err) => { if (err.status === 404) return false; throw err; }),
    [id, user && user.id],
    Boolean(user),
  );

  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState(null);

  async function run(action) {
    setActionError(null);
    setBusy(true);
    try {
      await action();
    } catch (err) {
      setActionError(err);
    } finally {
      setBusy(false);
    }
  }

  const onPhotoChange = (e) => {
    const file = e.target.files[0];
    e.target.value = ''; // allow choosing the same file again
    if (!file) return;
    if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type)) {
      setActionError({ message: 'Choose a JPEG, PNG or WebP image.' });
      return;
    }
    if (file.size > 5 * 1024 * 1024) {
      setActionError({ message: 'The photo must be at most 5 MB.' });
      return;
    }
    run(async () => place.setData(await placesService.uploadPhoto(id, file)));
  };
  const removePhoto = () =>
    run(async () => {
      await placesService.removePhoto(id);
      place.setData((current) => ({ ...current, photo_url: '' }));
    });
  const toggleSaved = () =>
    run(async () => {
      if (saved.data) await favoritesService.remove(id);
      else await favoritesService.add(Number(id));
      saved.reload();
    });
  const deletePlace = () => {
    if (!window.confirm('Delete this place with all its reviews?')) return;
    run(async () => {
      await placesService.remove(id);
      navigate('/my-places', { replace: true });
    });
  };

  if (place.loading && !place.data) return <Loader text="Loading place…" />;
  if (place.error) return <ErrorBox message={place.error} onRetry={place.reload} />;
  const p = place.data;
  const isOwner = Boolean(user) && p.owner_id === user.id;

  return (
    <section>
      <p><Link to="/">← All places</Link></p>
      <PlacePhoto place={p} size="hero" />

      {isOwner && (
        <div className="row photo-actions">
          <label className={`button secondary small${busy ? ' disabled' : ''}`}>
            {p.photo_url ? 'Replace photo' : 'Upload photo'}
            <input type="file" accept="image/jpeg,image/png,image/webp" hidden disabled={busy} onChange={onPhotoChange} />
          </label>
          {p.photo_url && <button type="button" className="danger small" disabled={busy} onClick={removePhoto}>Remove photo</button>}
        </div>
      )}
      {actionError && <ErrorBox message={actionError.message} details={actionError.details} />}

      <div className="title-row">
        <h1>{p.name}</h1>
        <div className="row">
          {user && (
            <button type="button" className={saved.data ? 'secondary' : ''} disabled={busy || saved.loading} onClick={toggleSaved}>
              {saved.data ? '★ Saved' : '☆ Save to favorites'}
            </button>
          )}
          {isOwner && (
            <>
              <Link to={`/places/${p.id}/edit`} className="button secondary">Edit</Link>
              <button type="button" className="danger" disabled={busy} onClick={deletePlace}>Delete</button>
            </>
          )}
        </div>
      </div>
      <p className="meta">
        <Link to={`/?city=${encodeURIComponent(p.city)}`}>{p.city}</Link>
        {p.category && <> · <Link to={`/?category=${encodeURIComponent(p.category)}`}>{p.category}</Link></>}
        {p.address && ` · ${p.address}`}
      </p>
      <p className="rating"><Stars value={p.avg_rating} /> {p.avg_rating ? p.avg_rating.toFixed(1) : 'no ratings'} <span className="muted">({p.reviews_count} reviews)</span></p>
      <p>{p.description}</p>
      <p className="hint">{p.owner ? `Added by ${p.owner}` : 'Curated place'}</p>

      <ReviewsSection placeId={id} onChanged={place.reload} />
    </section>
  );
}
