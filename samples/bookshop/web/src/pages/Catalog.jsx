import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api } from '../api';

export default function Catalog() {
  const [books, setBooks] = useState([]);
  useEffect(() => { api.get('/api/books').then(r => setBooks(r.data)); }, []);
  return <ul>{books.map(b => <li key={b.id}><Link to={`/books/${b.id}`}>{b.title}</Link></li>)}</ul>;
}
