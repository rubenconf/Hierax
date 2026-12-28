import { useEffect, useState } from 'react';
import { api } from '../api';

export default function Checkout() {
  const [orders, setOrders] = useState([]);
  useEffect(() => { api.get('/api/orders').then(r => setOrders(r.data)); }, []);
  const pay = () => api.post('/api/orders', { books: [1, 2], address: 'Example street 1' });
  return <section><button onClick={pay}>Pay</button>{orders.map(o => <p key={o.id}>{o.total}</p>)}</section>;
}
