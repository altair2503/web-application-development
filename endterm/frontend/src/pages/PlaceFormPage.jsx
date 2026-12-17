import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useAuth } from '../context/AuthContext.jsx';
import { categoriesService, citiesService, placesService } from '../services';
import { useAsync } from '../hooks/useAsync.js';
import { ErrorBox, Loader } from '../components/ui.jsx';

function PlaceForm({ place, onSaved }) {
  const cities = useAsync(() => citiesService.list({ sort: 'name', limit: 100 }), []);
  const categories = useAsync(() => categoriesService.list({ sort: 'name', limit: 100 }), []);
  const [form, setForm] = useState({
    name: place?.name || '',
    city_id: place?.city_id ? String(place.city_id) : '',
    category_id: place?.category_id ? String(place.category_id) : '',
    address: place?.address || '',
    description: place?.description || '',
  });
  const [error, setError] = useState(null);
  const [busy, setBusy] = useState(false);
  const set = (key) => (e) => setForm({ ...form, [key]: e.target.value });

  async function submit(e) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    const body = {
      name: form.name.trim(),
      city_id: form.city_id ? Number(form.city_id) : 0,
      category_id: form.category_id ? Number(form.category_id) : null,
      address: form.address.trim(),
      description: form.description.trim(),
    };
    try {
      const saved = place ? await placesService.update(place.id, body) : await placesService.create(body);
      onSaved(saved);
    } catch (err) {
      setError(err);
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} className="form card narrow-wide">
      <label>
        Name
        <input required maxLength={150} value={form.name} onChange={set('name')} />
      </label>
      <label>
        City
        <select required value={form.city_id} onChange={set('city_id')}>
          <option value="">— choose a city —</option>
          {((cities.data && cities.data.data) || []).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
        <small>Not in the list? <Link to="/cities">Add a city</Link> first.</small>
      </label>
      <label>
        Category
        <select value={form.category_id} onChange={set('category_id')}>
          <option value="">— none —</option>
          {((categories.data && categories.data.data) || []).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
      </label>
      <label>
        Address
        <input maxLength={300} value={form.address} onChange={set('address')} />
      </label>
      <label>
        Description
        <textarea maxLength={2000} value={form.description} onChange={set('description')} />
      </label>
      {(cities.error || categories.error) && <ErrorBox message={cities.error || categories.error} />}
      {error && <ErrorBox message={error.message} details={error.details} />}
      <div className="row">
        <button type="submit" disabled={busy}>{busy ? 'Saving…' : place ? 'Save changes' : 'Create place'}</button>
        <Link to={place ? `/places/${place.id}` : '/'} className="button secondary">Cancel</Link>
      </div>
    </form>
  );
}

// /places/new (create) and /places/:id/edit (edit your own place). Both are protected routes.
export default function PlaceFormPage() {
  const { id } = useParams();
  const { user } = useAuth();
  const navigate = useNavigate();
  const place = useAsync(() => placesService.get(id), [id], Boolean(id));

  if (id && place.loading) return <Loader text="Loading place…" />;
  if (id && place.error) return <ErrorBox message={place.error} onRetry={place.reload} />;
  if (id && place.data.owner_id !== user.id) {
    return (
      <section>
        <ErrorBox message="You can only edit places that you added." />
        <p><Link to={`/places/${id}`}>← Back to the place</Link></p>
      </section>
    );
  }

  return (
    <section>
      <h1>{id ? 'Edit place' : 'Add a place'}</h1>
      <PlaceForm place={id ? place.data : null} onSaved={(saved) => navigate(`/places/${saved.id}`)} />
    </section>
  );
}
