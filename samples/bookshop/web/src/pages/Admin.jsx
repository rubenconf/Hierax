import { api } from '../api';

export default function Admin() {
  const add = () => api.post('/api/admin/books', { title: 'A new book', price: 12, author_id: 1 });
  const remove = id => api.delete(`/api/admin/books/${id}`);
  const customers = () => api.get('/api/admin/customers');
  return (
    <nav>
      <button onClick={add}>Add book</button>
      <button onClick={() => remove(1)}>Delete book</button>
      <button onClick={customers}>Customers</button>
    </nav>
  );
}
