import { Link } from 'react-router-dom';
import { PlacePhoto, Stars } from './ui.jsx';

// One place in a grid. `actions` is optional extra buttons rendered under the text.
export default function PlaceCard({ place: p, actions }) {
  return (
    <li className="card">
      <Link to={`/places/${p.id}`}><PlacePhoto place={p} /></Link>
      <h2><Link to={`/places/${p.id}`}>{p.name}</Link></h2>
      <p className="meta">{p.city}{p.category ? ` · ${p.category}` : ''}</p>
      <p className="rating">
        <Stars value={p.avg_rating} /> {p.avg_rating ? p.avg_rating.toFixed(1) : 'no ratings'}
        <span className="muted"> ({p.reviews_count})</span>
      </p>
      <p className="clamp">{p.description}</p>
      {actions}
    </li>
  );
}
