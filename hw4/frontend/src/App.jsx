import { BrowserRouter, Link, Route, Routes, useNavigate } from 'react-router-dom';
import { AuthProvider, useAuth } from './auth.jsx';
import { Logo, RequireAuth } from './components.jsx';
import PlacesList from './pages/PlacesList.jsx';
import PlaceDetail from './pages/PlaceDetail.jsx';
import Login from './pages/Login.jsx';
import Signup from './pages/Signup.jsx';
import Favorites from './pages/Favorites.jsx';
import Profile from './pages/Profile.jsx';

function Header() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();

  function onLogout() {
    logout();
    navigate('/');
  }

  return (
    <header className="header">
      <Link to="/" className="brand"><Logo size={30} /> City Insights</Link>
      <nav>
        <Link to="/">Places</Link>
        {user ? (
          <>
            <Link to="/favorites">Favorites</Link>
            <Link to="/profile">{user.username}</Link>
            <button type="button" className="secondary" onClick={onLogout}>Log out</button>
          </>
        ) : (
          <>
            <Link to="/login">Log in</Link>
            <Link to="/signup">Sign up</Link>
          </>
        )}
      </nav>
    </header>
  );
}

function NotFound() {
  return (
    <section>
      <h1>Page not found</h1>
      <Link to="/">Back to places</Link>
    </section>
  );
}

export default function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Header />
        <main className="container">
          <Routes>
            <Route path="/" element={<PlacesList />} />
            <Route path="/places/:id" element={<PlaceDetail />} />
            <Route path="/login" element={<Login />} />
            <Route path="/signup" element={<Signup />} />
            <Route path="/favorites" element={<RequireAuth><Favorites /></RequireAuth>} />
            <Route path="/profile" element={<RequireAuth><Profile /></RequireAuth>} />
            <Route path="*" element={<NotFound />} />
          </Routes>
        </main>
      </BrowserRouter>
    </AuthProvider>
  );
}
