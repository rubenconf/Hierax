export function NewNote() {
  const save = () => fetch('/notes', { method: 'POST' });
  return <button onClick={save}>Save</button>;
}
