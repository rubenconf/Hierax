package scripts

import "testing"

func TestAHandlerInsideAWrapper(t *testing.T) {
	r := Read([]File{
		{"pages/api/cart.ts", "import measured from '../../measured';\nconst handler = async (req, res) => { switch (req.method) { case 'GET': return res.json(1); case 'POST': return res.json(2); } };\nexport default measured(handler);"},
		{"app/orders/route.ts", "import measured from '../../measured';\nconst list = async () => Response.json(1);\nexport const GET = measured(list);"},
		{"measured.ts", "const measured = (h) => { return async (req, res) => h(req, res); };\nexport default measured;"},
	})
	got := map[string]bool{}
	if r != nil {
		for _, x := range r.Routes {
			got[x.Method+" "+x.Path] = true
		}
	}
	if len(got) != 3 || !got["GET /api/cart"] || !got["POST /api/cart"] || !got["GET /orders"] {
		t.Errorf("%v", got)
	}
}
