package drawing

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"hierax/internal/code"
)

func systemOf(t *testing.T, files map[string]string) *Drawing {
	t.Helper()
	return systemWith(t, files, Hosting{})
}

func systemWith(t *testing.T, files map[string]string, o Hosting) *Drawing {
	t.Helper()
	root := fstest.MapFS{}
	for name, text := range files {
		root[name] = &fstest.MapFile{Data: []byte(text)}
	}
	r, err := code.AnalyzeFS(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	return FromCode(r, "shop").OfSystem("shop", r.Containers, r.Reach, r.Data, o)
}

var shopCode = map[string]string{
	"api/pom.xml": "<project/>",
	"api/src/OrderController.java": `@RestController
public class OrderController {
    private final OrderRepository orders;
    @PostMapping("/orders")
    public void add() { orders.insert(); }
    @GetMapping("/orders")
    public void all() { orders.all(); }
}`,
	"api/src/OrderRepository.java": `public class OrderRepository {
    private JdbcTemplate db;
    public void insert() { db.update("INSERT INTO orders (name) VALUES (?)"); }
    public void all() { db.query("SELECT id FROM orders"); }
}`,
}

const shopCompose = `services:
  api:
    build: ./api
    ports: ["8080:8080"]
    environment:
      DB_HOST: db
  db:
    image: postgres:16
    volumes: ["kept:/var/lib/postgresql/data"]
volumes:
  kept:
`

func TestSystemPutsTheCodeInsideItsContainer(t *testing.T) {
	files := map[string]string{"compose.yml": shopCompose}
	for k, v := range shopCode {
		files[k] = v
	}
	d := systemOf(t, files)
	in := map[string]string{}
	for _, z := range d.Zones {
		if z.ID == "" {
			continue
		}
		for _, id := range z.Nodes {
			in[id] = z.Name
		}
	}
	names := d.names()
	of := map[string]string{}
	for id, room := range in {
		of[names[id]] = room
	}
	if of["/orders"] != "api" || of["orders"] != "db" || of["api"] != "api" {
		t.Errorf("rooms = %v", of)
	}
	if _, ok := in["store-kept"]; ok || !slices.Contains(namesOf(d.Nodes), "kept") {
		t.Error("the volume is drawn, outside the rooms")
	}
	trip, err := d.Trip([]string{"browser", "api", "POST /orders"})
	if err != nil || len(trip.Path.Steps) != 3 || !trip.Path.Steps[2].Unsure {
		t.Errorf("one trip goes through the containers and the code, and says what is deduced: %v %v", trip, err)
	}
}

func TestSystemInsideAndNetworks(t *testing.T) {
	files := map[string]string{"compose.yml": `services:
  api:
    build: ./api
    ports: ["8080:8080"]
    networks: [front, back]
    environment:
      DB_HOST: db
  db:
    image: postgres:16
    networks: [back]
networks:
  front:
  back:
    internal: true
    ipam:
      config:
        - subnet: 10.5.0.0/24
`, "api/src/controllers/OrderController.java": shopCode["api/src/OrderController.java"], "api/src/repositories/OrderRepository.java": shopCode["api/src/OrderRepository.java"], "api/pom.xml": "<project/>"}
	d := systemOf(t, files)
	says := map[string]string{}
	for _, z := range d.Zones {
		if z.Name != "DOCKER" {
			says[z.Name] = strings.Join(z.Says, ", ")
		}
	}
	want := map[string]string{"front + back": "10.5.0.0/24, no way out, 1 container", "back": "10.5.0.0/24, no way out, 1 container", "api": "Backend, open: port 8080, 2 requests", "db": "Database, reachable from api, 1 table"}
	if !maps.Equal(says, want) {
		t.Errorf("zones = %v", says)
	}
	for _, n := range d.Nodes {
		if n.Name == "Controllers" {
			if len(n.Inside) != 1 || n.Inside[0].Name != "OrderController" || strings.Join(n.Inside[0].Parts, ", ") != "GET all, POST add" || n.Inside[0].Evidence[0].Site == "" {
				t.Errorf("inside = %+v", n.Inside)
			}
			return
		}
	}
	t.Error("there are controllers")
}

func TestSystemWithoutDocker(t *testing.T) {
	d := systemOf(t, shopCode)
	var rooms []string
	for _, z := range d.Zones {
		rooms = append(rooms, z.Name+": "+strings.Join(z.Says, ", "))
	}
	if got := strings.Join(rooms, " | "); got != "shop: 2 requests | Tables: 1 table" {
		t.Errorf("rooms = %s", got)
	}
	for _, n := range d.Nodes {
		if n.Place == nil {
			t.Errorf("%s has no place", n.Name)
		}
	}
}

func TestDeepenWithCircles(t *testing.T) {
	next := [][]int{{1}, {2}, {0, 3}, {}}
	if r := deepen(4, func(i int) []int { return next[i] }); !slices.Equal(r, []int{0, 1, 2, 3}) {
		t.Errorf("levels = %v", r)
	}
}

func TestSystemShowsTheCodeWithoutLayers(t *testing.T) {
	d := systemOf(t, map[string]string{
		"compose.yml":       "services:\n  worker:\n    build: ./worker\n  web:\n    build: ./web\n  db:\n    image: postgres:16\n",
		"worker/Program.cs": "public class Program {\n  public static void Main() { Save(); }\n  static void Save() { Run(\"INSERT INTO votes (id) VALUES (1)\"); }\n}\n",
		"worker/schema.sql": "CREATE TABLE votes (id INT PRIMARY KEY);\n",
		"web/server.js":     "const a = 1\n",
	})
	got := map[string][]string{}
	for _, z := range d.Zones {
		for _, n := range d.Nodes {
			if z.ID != "" && slices.Contains(z.Nodes, n.ID) && len(n.Inside) > 0 {
				got[z.Name] = append(got[z.Name], n.Name+": "+strings.Join(namesOf(n.Inside), ", "))
			}
		}
	}
	want := map[string][]string{"worker": {"Code: Program"}, "web": {"Code: server.js"}, "db": {"votes: votes"}}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("inside = %v", got)
	}
}

func TestSystemShowsTheForms(t *testing.T) {
	files := map[string]string{
		"web/src/NewOrder.jsx": "export default function NewOrder() {\n  const save = () => axios.post('/orders', { product: product, units: 2 })\n  return <form onSubmit={save}><input name=\"product\" /><input name=\"units\" /></form>\n}\n",
		"web/src/Orders.jsx":   "export default function Orders() { useEffect(() => { fetch('/orders') }, []); return <ul /> }\n",
	}
	for k, v := range shopCode {
		files[k] = v
	}
	d := systemOf(t, files)
	i := slices.IndexFunc(d.Nodes, func(n Node) bool { return n.Name == "NewOrder" })
	if i < 0 || d.Nodes[i].Kind != "screen" || strings.Join(d.Nodes[i].Parts, " ") != "product units" {
		t.Fatalf("the form is not drawn with its fields: %+v", d.Nodes)
	}
	names := d.names()
	j := slices.IndexFunc(d.Flows, func(f Flow) bool { return f.From == d.Nodes[i].ID })
	if j < 0 || names[d.Flows[j].To] != "/orders" || d.Flows[j].Carries != "POST product + units" || d.Flows[j].Kind != "request" {
		t.Errorf("what the form sends: %+v", d.Flows)
	}
}

func TestSystemTellsTheFrontendFromTheAPI(t *testing.T) {
	d := systemOf(t, map[string]string{
		"package.json":         "{}",
		"server/app.js":        "const app = express();\napp.get('/api/orders', (req, res) => res.json(db.query('select a from orders')));\napp.get('/about', (req, res) => res.render('about'));\n",
		"views/about.ejs":      "<h1>About</h1>",
		"web/src/Orders.jsx":   "export default function Orders() { useEffect(() => { fetch('/api/orders') }, []); return <ul /> }\n",
		"web/src/lib/dates.js": "export const today = () => new Date()\n",
	})
	names, got := d.names(), map[string][]string{}
	for _, z := range d.Zones {
		for _, g := range z.Grounds {
			for _, id := range g.Nodes {
				got[g.Name] = append(got[g.Name], names[id])
			}
		}
	}
	if !slices.Contains(got["Frontend"], "Orders") || !slices.Contains(got["Frontend"], "Frontend code") || strings.Join(got["API"], ",") != "/api/orders" || slices.Contains(got["Backend"], "Frontend code") {
		t.Errorf("grounds = %v", got)
	}
	kinds := map[string]string{}
	for _, f := range d.Flows {
		kinds[names[f.From]+" > "+names[f.To]] = f.Kind
	}
	if kinds["Orders > /api/orders"] != "request" || kinds["Whoever connects > /api/orders"] != "enter" {
		t.Errorf("lines = %v", kinds)
	}
}

func TestFieldsOfAClassThatOnlyHoldsData(t *testing.T) {
	r := tilesOf("a/User.java", []owner{{name: "User", site: "a/User.java:1", functions: []string{"User()", "getName()", "setName()", "isActive()", "toString()"}}}, nil, map[string]string{})
	if len(r) != 1 || strings.Join(r[0].Parts, ",") != "- name,- active" {
		t.Errorf("%+v", r)
	}
}
