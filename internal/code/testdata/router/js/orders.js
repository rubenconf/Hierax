fetch('api/orders').then(r => r.json());
fetch('api/orders', {
  method: 'POST',
  body: '{}',
});
