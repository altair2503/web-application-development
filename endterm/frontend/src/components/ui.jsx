import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';

// A missing page or item (404): says so and links back. Nothing to retry, so no "Try again".
export function NotFound({ title, to = '/', linkText = 'Back to places' }) {
  return (
    <section>
      <h1>{title}</h1>
      <Link to={to}>{linkText}</Link>
    </section>
  );
}

export function Loader({ text = 'Loading…' }) {
  return <p className="status" role="status">{text}</p>;
}

// Shows an API error; validation details (field -> problem) are listed under it.
export function ErrorBox({ message, details, onRetry }) {
  const fields = Object.entries(details || {});
  return (
    <div className="error" role="alert">
      <p>{message}</p>
      {fields.length > 0 && (
        <ul>
          {fields.map(([field, problem]) => (
            <li key={field}><strong>{field}</strong> {problem}</li>
          ))}
        </ul>
      )}
      {onRetry && <button type="button" className="secondary" onClick={onRetry}>Try again</button>}
    </div>
  );
}

export function Stars({ value }) {
  const rounded = Math.round(value || 0);
  return (
    <span className="stars" aria-label={`rating ${value || 0} of 5`}>
      {'★'.repeat(rounded)}{'☆'.repeat(5 - rounded)}
    </span>
  );
}

// Previous / next and page numbers. `meta` is the "meta" object of a list response.
export function Pagination({ meta, onPage }) {
  if (!meta || meta.pages <= 1) return null;
  const { page, pages } = meta;
  const numbers = [];
  for (let n = 1; n <= pages; n += 1) {
    if (n === 1 || n === pages || Math.abs(n - page) <= 1) numbers.push(n);
    else if (numbers[numbers.length - 1] !== '…') numbers.push('…');
  }
  return (
    <nav className="pagination" aria-label="Pages">
      <button type="button" className="secondary" disabled={page <= 1} onClick={() => onPage(page - 1)}>← Prev</button>
      {numbers.map((n, i) =>
        n === '…' ? (
          <span key={`gap${i}`} className="muted">…</span>
        ) : (
          <button key={n} type="button" className={n === page ? '' : 'secondary'}
            aria-current={n === page ? 'page' : undefined} onClick={() => onPage(n)}>{n}</button>
        ))}
      <button type="button" className="secondary" disabled={page >= pages} onClick={() => onPage(page + 1)}>Next →</button>
      <span className="muted total">{meta.total} total</span>
    </nav>
  );
}

export function Logo({ size = 32 }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" role="img" aria-label="City Insights logo">
      <defs>
        <linearGradient id="logo-gradient" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#2563eb" />
          <stop offset="1" stopColor="#7c3aed" />
        </linearGradient>
      </defs>
      <rect width="64" height="64" rx="14" fill="url(#logo-gradient)" />
      <path d="M32 8C22.6 8 15 15.4 15 24.5c0 12 14.2 27.6 16.1 29.6a1.3 1.3 0 0 0 1.8 0C34.8 52.1 49 36.5 49 24.5 49 15.4 41.4 8 32 8z" fill="#fff" />
      <g fill="#3b4fd8">
        <rect x="23.5" y="27" width="5" height="11" rx="1" />
        <rect x="29.75" y="18" width="5.5" height="20" rx="1" />
        <rect x="36" y="23" width="4.5" height="15" rx="1" />
      </g>
    </svg>
  );
}

// Emoji and colours for places that have no photo yet, by category.
const THEMES = {
  nature: ['🏞️', '#34d399', '#0ea5e9'],
  viewpoint: ['🔭', '#818cf8', '#38bdf8'],
  landmark: ['🏛️', '#f59e0b', '#ef4444'],
  entertainment: ['🎡', '#f472b6', '#a78bfa'],
  museum: ['🖼️', '#a78bfa', '#6366f1'],
  food: ['🍜', '#fb923c', '#f43f5e'],
  park: ['🌳', '#4ade80', '#16a34a'],
  history: ['🕌', '#fbbf24', '#b45309'],
  sport: ['⛷️', '#38bdf8', '#6366f1'],
  shopping: ['🛍️', '#f472b6', '#fb7185'],
};
const FALLBACK_THEME = ['📍', '#60a5fa', '#7c3aed'];

// size: "card" | "hero" | "thumb". Falls back to a coloured placeholder if there is no photo or it fails to load.
export function PlacePhoto({ place, size = 'card' }) {
  const [failed, setFailed] = useState(false);
  useEffect(() => setFailed(false), [place.photo_url]);

  if (place.photo_url && !failed) {
    return <img className={`photo ${size}`} src={place.photo_url} alt={place.name} loading="lazy" onError={() => setFailed(true)} />;
  }
  const [emoji, from, to] = THEMES[place.category] || FALLBACK_THEME;
  return (
    <div className={`photo ${size} placeholder`} style={{ background: `linear-gradient(135deg, ${from}, ${to})` }}
      role="img" aria-label={`${place.name}: no photo yet`}>
      <span aria-hidden="true">{emoji}</span>
    </div>
  );
}
