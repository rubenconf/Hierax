package network

import (
	"slices"
	"strings"
	"testing"
)

func TestReach_doors(t *testing.T) {
	for name, x := range map[string]struct{ code, listens, network, internet string }{
		"only here":        {"s = HTTPServer(('127.0.0.1', 8000), H)", "computer", "no", "no"},
		"everyone":         {"app.listen(3000);", "all", "yes", "maybe"},
		"everyone in go":   {`http.ListenAndServe(":8080", nil)`, "all", "yes", "maybe"},
		"one address":      {"server.bind_to_port(ip, 80);", "address", "yes", "maybe"},
		"looks from where": {"server.bind_to_port(ip, 80);\nif (!isPrivate(r.remote_addr)) { r.status = forbidden; }", "address", "yes", "no"},
		"asks the router":  {"app.listen(3000);\nclient.AddPortMapping(3000);", "all", "yes", "maybe"},
		"local elsewhere":  {"const db = 'localhost';\nserver.listen(options);", "unknown", "maybe", "maybe"},
	} {
		files := []File{{"a.js", x.code}}
		r := ReadReach(files, Read(files, ""))
		if len(r.Doors) != 1 {
			t.Errorf("%s: %+v", name, r)
			continue
		}
		if d := r.Doors[0]; d.Listens != x.listens || d.Network.Can != x.network || d.Internet.Can != x.internet || d.Internet.Site == "" {
			t.Errorf("%s: %+v", name, d)
		}
	}
}

func TestReach_exits(t *testing.T) {
	r := ReadReach([]File{
		{"a.js", "// fetch('https://commented.example')\nfetch('/api/list');\nfetch(\n  'https://api.example.com/x');\nfetch(address);\nnew WebSocket('ws://192.168.1.9:80');\nconst link = 'https://only-text.example';"},
		{"b.py", "requests.get('http://localhost:9000')\nrequests.post('https://api.example.com/y')"},
		{"c.html", "<a href=\"https://link.example\">x</a>\n<script src=\"https://cdn.example/x.js\"></script>"},
		{"d.cpp", "int s = ::socket(AF_INET, SOCK_DGRAM, 0);\nconnect(socket, 1, 2) == 0;\nif (::connect(sock, 1, 2)) {}"},
	}, nil)
	got := []string{}
	for _, e := range r.Exits {
		got = append(got, e.Zone+" "+e.Host+" "+strings.Join(e.Sites, ","))
	}
	slices.Sort(got)
	expected := []string{"computer localhost b.py:1", "internet api.example.com a.js:3,b.py:2", "internet cdn.example c.html:2",
		"network 192.168.1.9 a.js:6", "nobody  d.cpp:3", "unknown  a.js:5"}
	if !slices.Equal(got, expected) {
		t.Errorf("exits = %q", got)
	}
}

func TestPublished(t *testing.T) {
	if d := Published("docker/compose.yml:4", "8080", false); d.File != "compose.yml" || d.Listens != "all" || d.Network.Can != "yes" {
		t.Errorf("%+v", d)
	}
	if d := Published("compose.yml:4", "3306", true); d.Computer.Can != "yes" || d.Network.Can != "no" {
		t.Errorf("%+v", d)
	}
}

func TestKindOf(t *testing.T) {
	for ip, kind := range map[string]string{"127.0.0.1": "this", "192.168.1.4": "private", "8.8.8.8": "public", "fe80::1": "link", "2a00::1": "public", "fd00::1": "private", "100.64.1.1": "private", "x": ""} {
		if k := kindOf(ip); k != kind {
			t.Errorf("%s = %q", ip, k)
		}
	}
}

func TestReach_followsTheAddress(t *testing.T) {
	r := ReadReach([]File{
		{"config/services.php", "return [\n  'maps' => [\n    'key' => env('MAPS_KEY'),\n    'url' => 'https://maps.example.org/v2',\n  ],\n  'pay' => [\n    'url' => env('PAY_URL', 'https://pay.example.org'),\n  ],\n];"},
		{"app/Maps.php", "function resolveBaseUrl(): string\n{\n  return config('services.maps.url');\n}"},
		{"app/Pay.php", "Http::withToken($t)\n  ->post(config('services.pay.url'), $data);"},
		{"src/constants.ts", "export const NEWS_URL = 'https://news.example.org/feed';"},
		{"src/news.ts", "import { NEWS_URL } from './constants';\nconst url = `${NEWS_URL}?page=${page}`;\nconst r = await fetch(url, { headers: { Referer: 'https://other.example.org' } });"},
		{"src/env.ts", "fetch(`${process.env.STOCK_URL}/items`);\nfetch('https://u:pw@bank.example.org/a?token=abcdef123');\nstore.fetch();\nawait fetch();"},
		{"hc/base.py", "class Push(Base):\n    URL = 'https://push.example.org/send'\n    def notify(self):\n        self.post(self.URL, json=x)\n        self.post(other)"},
		{"src/pay.ts", "import Stripe from 'stripe';\nconst help = 'https://help.shop.org/faq';"},
	}, nil)
	got := []string{}
	for _, e := range r.Exits {
		urls := []string{}
		for _, u := range e.URLs {
			urls = append(urls, u.URL)
		}
		got = append(got, strings.TrimSpace(e.Name+" "+strings.Join(urls, " ")))
	}
	slices.Sort(got)
	expected := []string{"STOCK_URL", "api.stripe.com", "bank.example.org https://bank.example.org/a?token=…", "maps.example.org https://maps.example.org/v2",
		"news.example.org https://news.example.org/feed?page={page}", "pay.example.org https://pay.example.org", "push.example.org https://push.example.org/send"}
	if !slices.Equal(got, expected) {
		t.Errorf("exits = %q", got)
	}
	if len(r.Loose) != 1 || r.Loose[0].URL != "https://help.shop.org/faq" {
		t.Errorf("loose = %+v", r.Loose)
	}
}

func TestReach_issues(t *testing.T) {
	r := ReadReach([]File{
		{"src/a.ts", "const to = req.query.url;\nawait fetch(to);\nfetch('https://api.example.net/x?api_key=abcdef');\nfetch(`https://api.example.net/y?api_key=${key}`);"},
		{"b.py", "requests.get('http://plain.example.net/z', verify=False)\nrequests.get('http://localhost:80')"},
		{"c.html", "<script src=\"https://cdn.example.net/x.js\"></script>\n<script src=\"https://cdn.example.net/y.js\" integrity=\"sha384-x\"></script>"},
		{"d.vue", "fetch(new URLSearchParams(location.search).get('x'))"},
	}, nil)
	got := []string{}
	for _, x := range r.Issues {
		got = append(got, x.Severity+" "+x.Title+" "+x.Site)
		if x.Reason == "" || x.Fix == "" || strings.Contains(x.About, "abcdef") {
			t.Errorf("%+v", x)
		}
	}
	expected := []string{"high Whoever calls chooses the address src/a.ts:2", "high A key is written in the code src/a.ts:3", "high Does not check who answers b.py:1",
		"medium A key travels in the address src/a.ts:4", "medium Travels without encryption b.py:1", "low Runs code from another site c.html:1"}
	if !slices.Equal(got, expected) {
		t.Errorf("issues = %q", got)
	}
}

func TestWhoItTalksTo(t *testing.T) {
	for name, x := range map[string]struct {
		files []File
		want  string
	}{
		"Rust, by a client of the program":         {[]File{{"a.rs", "let r = context.client().get(url.as_str()).send().await?;"}}, "Decided at run time"},
		"Rust, a function called fetch is not one": {[]File{{"a.rs", "pub fn fetch(conn: &mut C) {}\nTag::fetch(conn)"}}, ""},
		"Go, two variables called the same":        {[]File{{"a.go", "req, err := http.NewRequest(http.MethodPost, w.URL, body)\n} else if w.ok {"}, {"b.go", "URL = \"https://swift.test.org\""}}, "Decided at run time"},
		"Go, an address in pieces":                 {[]File{{"a.go", "c.endpoint = \"https://files.\" + region + \".aws.com\"\nhttp.Get(c.endpoint)"}}, "Decided at run time"},
		"C#, whoever calls gives it":               {[]File{{"a.cs", "var url = \"https://one.org\";\npublic Task Get(string url, int n)\n{\nreturn httpClient.GetAsync(url, n);"}}, "Decided at run time"},
		"C#, a constant beside it":                 {[]File{{"a.cs", "const string ApiUrl = \"https://api.one.org\";\nclient.GetAsync(new Uri(ApiUrl + \"/x\"), n);"}}, "api.one.org"},
		"an imported one is followed":              {[]File{{"a.js", "import { base } from './b'\nfetch(base + '/x')"}, {"b.js", "export const base = 'https://api.one.org'"}}, "api.one.org"},
		"a database that is a file is nobody":      {[]File{{"a.go", "sql.Open(\"sqlite3\", path)"}}, ""},
	} {
		got := []string{}
		for _, e := range talks(x.files).Exits {
			got = append(got, e.Name)
		}
		if g := strings.Join(got, ", "); g != x.want {
			t.Errorf("%s: %q, want %q", name, g, x.want)
		}
	}
}

func TestWrittenKeys(t *testing.T) {
	key := "const k = 'sk_" + "live_aB3dE5fG7hJ9kL2mN4pQ6rS8';"
	var got []string
	for _, x := range written([]File{{Path: "src/pay.ts", Text: "\n" + key}, {Path: "app/buy.tsx", Text: "'use client';\n" + key}, {Path: "tests/pay.ts", Text: key}}) {
		got = append(got, x.Severity+" "+x.About+" "+x.Site)
	}
	if want := "medium Stripe src/pay.ts:2, high Stripe app/buy.tsx:2"; strings.Join(got, ", ") != want {
		t.Errorf("got %v", got)
	}
}

func TestPortIn(t *testing.T) {
	for line, want := range map[string]string{
		"py: s.listen(16)":                                      "",
		"py: s.listen(min(most, 128))":                          "",
		"cc: if (bind(fd, a, n) != 0 || listen(fd, 128) == -1)": "",
		"go: x(21); net.Listen(\"tcp\", \":7000\")":             "7000",
		`.listen(port, "127.0.0.1", () =>`:                      "",
		`server.listen(3000, "127.0.0.1")`:                      "3000",
		`net.Listen("tcp", "127.0.0.1:8080")`:                   "8080",
		`app.run(host="0.0.0.0", port=5000)`:                    "5000",
	} {
		ext, text, is := strings.Cut(line, ": ")
		if !is || len(ext) > 2 {
			ext, text = "js", line
		}
		if got := portIn(File{Path: "a." + ext, Text: text}); got != want {
			t.Errorf("%s = %q", line, got)
		}
	}
}
