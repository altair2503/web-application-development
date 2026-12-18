import { useState } from 'react';
import { ErrorBox } from './ui.jsx';

// Create or edit form for a city / category. `kind` is an entry of KINDS (pages/catalogKinds.js).
export default function CatalogForm({ kind, item, onSubmit, onCancel }) {
  const [form, setForm] = useState(() =>
    Object.fromEntries(kind.fields.map((f) => [f.key, item ? item[f.key] || '' : ''])));
  const [error, setError] = useState(null);
  const [busy, setBusy] = useState(false);

  async function submit(e) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      await onSubmit(Object.fromEntries(Object.entries(form).map(([k, v]) => [k, v.trim()])));
    } catch (err) {
      setError(err);
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} className="form">
      {kind.fields.map((f) => (
        <label key={f.key}>
          {f.label}
          {f.multiline ? (
            <textarea maxLength={f.max} value={form[f.key]} onChange={(e) => setForm({ ...form, [f.key]: e.target.value })} />
          ) : (
            <input required={f.required} maxLength={f.max} value={form[f.key]}
              onChange={(e) => setForm({ ...form, [f.key]: e.target.value })} />
          )}
        </label>
      ))}
      {error && <ErrorBox message={error.message} details={error.details} />}
      <div className="row">
        <button type="submit" disabled={busy}>{busy ? 'Saving…' : item ? 'Save changes' : `Add ${kind.noun}`}</button>
        <button type="button" className="secondary" onClick={onCancel}>Cancel</button>
      </div>
    </form>
  );
}
