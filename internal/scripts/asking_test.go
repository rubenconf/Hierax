package scripts

import "testing"

func TestAskingIsNotAnswering(t *testing.T) {
	r := Read([]File{{"a.js", `define('x', ['api'], function (api) {
  api.del('/files/1', {}).then(() => ok());
  api.put('/users/1', { name }, function (err) { show(err); });
  api.get('/groups', {}, (data) => show(data));
});
module.exports = (app) => {
  app.del('/orders/:id', (req, res) => res.end());
  app.get('/orders', list);
};`}})
	if r == nil || len(r.Routes) != 2 || r.Routes[0].Path != "/orders" || r.Routes[1].Method != "DELETE" {
		t.Fatalf("%+v", r)
	}
}
