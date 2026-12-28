import { useState } from 'react';
import { api } from '../api';

export default function SignIn() {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const enter = async () => {
    const r = await api.post('/api/login', { email, password });
    localStorage.setItem('token', r.data.token);
  };
  return (
    <form>
      <input value={email} onChange={e => setEmail(e.target.value)} />
      <input type="password" value={password} onChange={e => setPassword(e.target.value)} />
      <button type="button" onClick={enter}>Sign in</button>
    </form>
  );
}
