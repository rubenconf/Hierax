package scripts

import "testing"

func TestTheNameOfACheckDoesNotMatter(t *testing.T) {
	who := File{"lib/a.ts", "export default async function xq(req) { const h = req.headers.authorization; return h ? { id: 1 } : null }"}
	for code, want := range map[string]bool{
		"const t = await xq(req); if (!t?.id) return res.status(404).json({}); res.json(all())":          true,
		"const t = await xq(req); if (!t) { throw new Error() } res.json(all())":                         true,
		"const t = await xq(req); res.json(all(t))":                                                      false,
		"const t = await other(req); if (!t) return res.status(404).json({}); res.json(all())":           false,
		"const t = await xq(req); const all = 1; if (!all) return res.status(404).json({}); res.json(t)": false,
	} {
		r := Read([]File{who, {"pages/api/pay.ts", "import xq from \"../../lib/a\"\nfunction other() { return 1 }\nexport default async function handler(req, res) { " + code + " }"}})
		if r == nil || len(r.Routes) != 1 {
			t.Fatalf("%s: %+v", code, r)
		}
		if got := len(r.Routes[0].Access) > 0; got != want {
			t.Errorf("%s: %v", code, got)
		}
	}
}
