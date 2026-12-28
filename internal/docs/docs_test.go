package docs

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"hierax/internal/network"
)

const written = `openapi: 3.0.0
info: { version: "2.1" }
servers:
  - url: https://api.stock.example/v1
paths:
  /items:
    get:
      parameters:
        - { name: page, in: query }
        - { name: X-Trace, in: header }
      responses:
        "200":
          content:
            application/json:
              schema:
                type: array
                items: { $ref: '#/components/schemas/Item' }
    post:
      requestBody:
        content:
          application/json:
            schema: { $ref: '#/components/schemas/Item' }
      responses: { "201": { description: made } }
  /items/search:
    get:
      responses: { "200": { description: found } }
  /items/{id}:
    get:
      deprecated: true
      responses: { "200": { description: one } }
    delete:
      responses: { "204": { description: gone } }
  /items/{id}/reserve:
    post:
      responses: { "200": { description: kept } }
components:
  schemas:
    Item:
      allOf:
        - properties: { id: { type: string } }
        - properties: { price: { type: number } }
`

func TestRead(t *testing.T) {
	s := Read(written)
	if s == nil || len(s.Endpoints) != 6 || s.Version != "2.1" || s.base != "/v1" {
		t.Fatalf("sheet = %+v", s)
	}
	if e := s.Endpoints[0]; strings.Join(e.Takes, " ") != "page" || strings.Join(e.Gives, " ") != "id price" {
		t.Errorf("the list = %+v", e)
	}
	if e := s.Endpoints[1]; strings.Join(e.Takes, " ") != "id price" || e.Old {
		t.Errorf("the new one = %+v", e)
	}
	old := Read(`{"swagger":"2.0","basePath":"/v2","info":{"version":"1"},"paths":{"/pets":{"get":{"deprecated":true,"responses":{"200":{"schema":{"properties":{"name":{}}}}}}}}}`)
	if old == nil || old.base != "/v2" || !old.Endpoints[0].Old || old.Endpoints[0].Gives[0] != "name" {
		t.Errorf("Swagger 2 = %+v", old)
	}
	for _, text := range []string{"", "<html>", `{"a":1}`, "openapi: 3.0.0\npaths: {}"} {
		if Read(text) != nil {
			t.Errorf("%q is not a documentation", text)
		}
	}
}

func TestCompare(t *testing.T) {
	s := Read(written)
	for ask, want := range map[string]string{
		"GET /v1/items":                "GET /items",
		"GET /items?page=2":            "GET /items",
		"GET /v1/items/${id}":          "GET /items/{id}",
		"GET /v1/items/search":         "GET /items/search",
		"GET /v1/items/7":              "GET /items/{id}",
		"POST /v1/items/${id}/reserve": "POST /items/{id}/reserve",
		"PUT /v1/items":                "not in it",
		"GET /v1/prices":               "not in it",
		" /v1/items":                   "not said",
		" /v1/items/search":            "not said",
		"GET ${path}":                  "not said",
		" items.create":                "POST /items",
		" items.list":                  "GET /items",
		" items.del":                   "DELETE /items/{id}",
		" items.reserve":               "POST /items/{id}/reserve",
		" prices.guess":                "not said",
		" init":                        "not said",
	} {
		method, path, _ := strings.Cut(ask, " ")
		u := s.Compare([]network.Ask{{Method: method, Path: path}})
		got := map[int]string{NotIn: "not in it", NotSaid: "not said"}[u.Used[0]]
		if e := u.How(0); e != nil {
			got = e.Method + " " + e.Path
		}
		if got != want {
			t.Errorf("%s: %s, want %s", ask, got, want)
		}
	}
	if u := s.Compare([]network.Ask{{Method: "GET", Path: "/items"}}); len(u.Rest()) != 5 {
		t.Errorf("not used = %+v", u.Rest())
	}
}

func shelf(t *testing.T, seen *[]string) *Library {
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seen = append(*seen, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/providers.json":
			fmt.Fprint(w, `{"data":["stock.example","many.example"]}`)
		case "/stock.example.json":
			fmt.Fprintf(w, `{"apis":{"stock.example":{"info":{"x-origin":[{"url":"%s/moved.yaml"}]},"updated":"2024-02-03T00:00:00Z","swaggerUrl":"%s/copy.yaml"}}}`, s.URL, s.URL)
		case "/many.example.json":
			fmt.Fprintf(w, `{"apis":{"many.example:maps":{"info":{"x-origin":[{"url":"%s/copy.yaml"}]}},"many.example:mail":{}}}`, s.URL)
		case "/copy.yaml", "/openapi.yaml":
			fmt.Fprint(w, written)
		case "/@shop/tickets/latest":
			fmt.Fprintf(w, `{"version":"1.4.0","dist":{"tarball":"%s/tickets.tgz"}}`, s.URL)
		case "/tickets-py/json":
			fmt.Fprintf(w, `{"info":{"version":"0.2"},"urls":[{"url":"%s/py.tar.gz"}]}`, s.URL)
		case "/tickets.tgz":
			w.Write(packed(t, map[string]string{
				"package/dist/index.js":     `const { McpServer } = require("@modelcontextprotocol/sdk/server/mcp.js"); const s = new McpServer({ name: "tickets" }); s.registerTool("open_ticket", { description: "x", inputSchema: { email: z.string(), text: z.string() } }, async () => ({}));`,
				"package/test/index.js":     `s.registerTool("only_a_test", { inputSchema: {} }, async () => ({}));`,
				"package/../../outside.txt": "never written",
			}))
		case "/py.tar.gz":
			w.Write(packed(t, map[string]string{"t/server.py": "from mcp.server.fastmcp import FastMCP\nmcp = FastMCP('t')\n@mcp.tool()\ndef close_ticket(number: int):\n    return number\n"}))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return &Library{client: s.Client(), directory: s.URL + "/", npm: s.URL + "/", pypi: s.URL + "/", scheme: "http"}
}

func packed(t *testing.T, files map[string]string) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for name, text := range files {
		if err := w.WriteHeader(&tar.Header{Name: name, Size: int64(len(text)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(text))
	}
	w.Close()
	z.Close()
	return b.Bytes()
}

func TestOfAPI(t *testing.T) {
	var seen []string
	l := shelf(t, &seen)
	s, err := l.OfAPI(t.Context(), "api.stock.example")
	if err != nil || len(s.Endpoints) != 6 || s.Copied != "2024-02-03" {
		t.Errorf("if the one of the company is not there, the copy with its date: %+v %v", s, err)
	}
	if s, err = l.OfAPI(t.Context(), "maps.many.example"); err != nil || s.Copied != "" {
		t.Errorf("one of many = %+v %v", s, err)
	}
	if _, err = l.OfAPI(t.Context(), "other.many.example"); err != errNotListed {
		t.Errorf("which of them is not known = %v", err)
	}
	seen = nil
	if _, err = l.OfAPI(t.Context(), "private.shop.test"); err != errNotListed || len(seen) != 1 {
		t.Errorf("a name that is not public is not sent: %v %v", seen, err)
	}
}

func TestAsk(t *testing.T) {
	var seen []string
	l := shelf(t, &seen)
	if s, err := l.Ask(t.Context(), strings.TrimPrefix(l.npm, "http://")[:len(l.npm)-8]); err != nil || len(s.Endpoints) != 6 {
		t.Errorf("%+v %v", s, err)
	}
	if slices.ContainsFunc(seen, func(s string) bool { return !strings.HasPrefix(s, "GET ") }) || len(seen) > len(usualPlaces) {
		t.Errorf("asked = %v", seen)
	}
}

func TestOfServer(t *testing.T) {
	var seen []string
	l := shelf(t, &seen)
	s, err := l.OfServer(t.Context(), "npx @shop/tickets")
	if err != nil || len(s.Endpoints) != 1 || s.Endpoints[0].Path != "open_ticket" || strings.Join(s.Endpoints[0].Takes, " ") != "email text" || s.Version != "1.4.0" {
		t.Errorf("npm = %+v %v", s, err)
	}
	s, err = l.OfServer(t.Context(), "uvx tickets-py")
	if err != nil || s.Endpoints[0].Path != "close_ticket" || s.Endpoints[0].Takes[0] != "number" {
		t.Errorf("PyPI = %+v %v", s, err)
	}
	for _, runs := range []string{"", "node server.js", "npx ../here", "docker run tickets"} {
		if _, err = l.OfServer(t.Context(), runs); err != errNoPackage {
			t.Errorf("%q: %v", runs, err)
		}
	}
}

func TestPackageOf(t *testing.T) {
	for runs, want := range map[string]string{"npx @shop/tickets@1.2.0": "npm @shop/tickets 1.2.0", "npx tickets@latest": "npm tickets ", "uvx tickets==0.3": "PyPI tickets 0.3", "python x.py": "  "} {
		if a, b, c := packageOf(runs); a+" "+b+" "+c != want {
			t.Errorf("%s: %q", runs, a+" "+b+" "+c)
		}
	}
}

func TestOnlyPublic(t *testing.T) {
	for address, allowed := range map[string]bool{"127.0.0.1:443": false, "10.0.0.4:443": false, "169.254.169.254:80": false, "[::1]:443": false, "[::ffff:192.168.1.1]:443": false, "93.184.215.14:443": true} {
		if got := onlyPublic("", address, nil) == nil; got != allowed {
			t.Errorf("%s: %v", address, got)
		}
	}
}
