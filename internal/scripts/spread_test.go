package scripts

import "testing"

func TestAnObjectSpreadIntoItself(t *testing.T) {
	got := Asks([]File{{"a.js", `let order = { ...order, total };
let a = { ...b, one }; let b = { ...a, two };
fetch('https://api.shop.example/x', { method: 'POST', body: JSON.stringify(order) });
fetch('https://api.shop.example/y', { method: 'POST', body: JSON.stringify(a) });`}})
	if len(got) != 2 || got[0].Sends != "order, total" || got[1].Sends != "a, two, one" {
		t.Errorf("%+v", got)
	}
}
