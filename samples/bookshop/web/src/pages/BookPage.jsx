import { useEffect, useState } from 'react';
import { useParams } from 'react-router-dom';
import { api } from '../api';

export default function BookPage() {
  const { id } = useParams();
  const [book, setBook] = useState(null);
  const [text, setText] = useState('');
  useEffect(() => { api.get(`/api/books/${id}`).then(r => setBook(r.data)); }, [id]);
  const review = () => api.post(`/api/books/${id}/reviews`, { text, stars: 5 });
  return (
    <article>
      <h1>{book?.title}</h1>
      <textarea value={text} onChange={e => setText(e.target.value)} />
      <button onClick={review}>Send review</button>
    </article>
  );
}
