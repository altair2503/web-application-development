import { BrowserRouter, Route, Routes } from 'react-router-dom';
import { AuthProvider } from './context/AuthContext.jsx';
import Header from './components/Header.jsx';
import RequireAuth from './components/RequireAuth.jsx';
import { NotFound } from './components/ui.jsx';
import PlacesList from './pages/PlacesList.jsx';
import PlaceDetail from './pages/PlaceDetail.jsx';
import PlaceFormPage from './pages/PlaceFormPage.jsx';
import Catalog from './pages/Catalog.jsx';
import CatalogDetail from './pages/CatalogDetail.jsx';
import Favorites from './pages/Favorites.jsx';
import Profile from './pages/Profile.jsx';
import Login from './pages/Login.jsx';
import Signup from './pages/Signup.jsx';

const protect = (element) => <RequireAuth>{element}</RequireAuth>;

export default function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Header />
        <main className="container">
          <Routes>
            {/* public (guests and signed-in users) */}
            <Route path="/" element={<PlacesList key="all" />} />
            <Route path="/places/:id" element={<PlaceDetail />} />
            <Route path="/cities" element={<Catalog key="cities" kind="cities" />} />
            <Route path="/categories" element={<Catalog key="categories" kind="categories" />} />
            <Route path="/cities/:id" element={<CatalogDetail kind="cities" />} />
            <Route path="/categories/:id" element={<CatalogDetail kind="categories" />} />
            <Route path="/login" element={<Login />} />
            <Route path="/signup" element={<Signup />} />
            {/* protected: signed-in users only */}
            <Route path="/places/new" element={protect(<PlaceFormPage />)} />
            <Route path="/places/:id/edit" element={protect(<PlaceFormPage />)} />
            <Route path="/my-places" element={protect(<PlacesList key="mine" mine />)} />
            <Route path="/favorites" element={protect(<Favorites />)} />
            <Route path="/profile" element={protect(<Profile />)} />
            <Route path="*" element={<NotFound title="Page not found" />} />
          </Routes>
        </main>
      </BrowserRouter>
    </AuthProvider>
  );
}
