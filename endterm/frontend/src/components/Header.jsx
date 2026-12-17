import { Link, NavLink, useNavigate } from 'react-router-dom';
import { useAuth } from '../context/AuthContext.jsx';
import { Logo } from './ui.jsx';

export default function Header() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();

  async function onLogout() {
    await logout();
    navigate('/');
  }

  return (
    <header className="header">
      <Link to="/" className="brand"><Logo size={30} /> City Insights</Link>
      <nav>
        <NavLink to="/" end>Places</NavLink>
        <NavLink to="/cities">Cities</NavLink>
        <NavLink to="/categories">Categories</NavLink>
        {user ? (
          <>
            <NavLink to="/my-places">My places</NavLink>
            <NavLink to="/favorites">Favorites</NavLink>
            <NavLink to="/places/new" className="button small">+ Add place</NavLink>
            <NavLink to="/profile">{user.username}</NavLink>
            <button type="button" className="secondary" onClick={onLogout}>Log out</button>
          </>
        ) : (
          <>
            <NavLink to="/login">Log in</NavLink>
            <NavLink to="/signup" className="button small">Sign up</NavLink>
          </>
        )}
      </nav>
    </header>
  );
}
