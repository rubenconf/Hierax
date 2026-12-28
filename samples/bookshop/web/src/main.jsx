import { createRoot } from 'react-dom/client';
import { BrowserRouter, Route, Routes } from 'react-router-dom';
import Admin from './pages/Admin';
import BookPage from './pages/BookPage';
import Catalog from './pages/Catalog';
import Checkout from './pages/Checkout';
import SignIn from './pages/SignIn';

createRoot(document.getElementById('root')).render(
  <BrowserRouter>
    <Routes>
      <Route path="/" element={<Catalog />} />
      <Route path="/books/:id" element={<BookPage />} />
      <Route path="/checkout" element={<Checkout />} />
      <Route path="/sign-in" element={<SignIn />} />
      <Route path="/admin" element={<Admin />} />
    </Routes>
  </BrowserRouter>,
);
