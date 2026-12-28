package forms

import (
	"slices"
	"strings"
	"testing"
)

type lesson struct {
	kind, site string
	says       []string
	covers     string
}

func TestAFormIsLearntFromOneExample(t *testing.T) {
	for name, c := range map[string]struct {
		files   []File
		lessons []lesson
		want    string
	}{
		"a function of the project, with the method apart": {
			[]File{
				{"r/users.js", "module.exports = () => {\n  declare(router, 'get', '/:uid', [checkUser], users.one);\n  declare(router, 'delete', '/:uid', [checkUser, onlyAdmin], users.drop);\n};\n"},
				{"r/posts.js", "declare(router, 'post', '/',\n  [checkUser],\n  posts.add);\n// declare(router, 'get', '/old', x);\ndeclare(router, 'get', name, x);\n"},
			},
			[]lesson{{"request", "r/users.js:2", []string{"GET /api/users/{uid}"}, ""}, {"under", "r/posts.js:3", []string{"/api/posts"}, "r/posts.js"}, {"access", "r/users.js:3", []string{"onlyAdmin"}, ""}},
			"GET /api/users/{uid} | DELETE /api/users/{uid} onlyAdmin | POST /api/posts",
		},
		"the method in a constant": {
			[]File{{"a.go", "\tmux.Register(http.MethodGet, \"/status\", s.status)\n\tmux.Register(http.MethodPost, \"/scan\", s.scan)\n"}},
			[]lesson{{"request", "a.go:1", []string{"GET /status"}, ""}},
			"GET /status | POST /scan",
		},
		"the method in another call of the chain": {
			[]File{{"a.php", "$this\n  ->setVerb(self::METHOD_GET)\n  ->setAddress('/v1/teams')\n  ->label('x');\n$this\n  ->setVerb(self::METHOD_PATCH)\n  ->setAddress('/v1/teams/:teamId')\n  ->label('y');\n"}},
			[]lesson{{"request", "a.php:3", []string{"GET /v1/teams"}, ""}},
			"GET /v1/teams | PATCH /v1/teams/{teamId}",
		},
		"one line that gives several, inside blocks": {
			[]File{{"routes.rb", "space :api do\n  space :v1 do\n    things :notes, :tags, only: [:x]\n    get '/me', to: 'me#show'\n  end\n  things :old\nend\nthings :pages\n"}},
			[]lesson{{"group", "routes.rb:1", []string{"/api"}, ""}, {"request", "routes.rb:3", []string{"GET /api/v1/notes", "DELETE /api/v1/notes/{id}"}, ""}, {"request", "routes.rb:4", []string{"GET /api/v1/me"}, ""}},
			"GET /api/v1/notes | DELETE /api/v1/notes/{id} | GET /api/v1/tags | DELETE /api/v1/tags/{id} | GET /api/v1/me | GET /api/old | DELETE /api/old/{id} | GET /pages | DELETE /pages/{id}",
		},
		"a line that chooses some of them": {
			[]File{{"a.rb", "things :notes, by: :notes\nthings :tags, only: [:list], by: :notes\nthings :users, except: :drop\n"}},
			[]lesson{{"request", "a.rb:1", []string{"GET /notes if list", "DELETE /notes/{id} if drop"}, ""}},
			"GET /notes | DELETE /notes/{id} | GET /tags | GET /users",
		},
		"what is not an address": {
			[]File{{"a.rb", "get '/me'\ntext.sub(x).delete('/')\nget 'a text'\ndelete '='\nget 'you'\n"}},
			[]lesson{{"request", "a.rb:1", []string{"GET /me"}, ""}},
			"GET /me | GET /you",
		},
		"arguments with a name, in any order": {
			[]File{{"a.php", "#[Answers(verb: 'GET', url: '/apps')]\npublic function a() {}\n#[Answers(url: '/apps/{id}', verb: 'PUT')]\npublic function b() {}\n"}},
			[]lesson{{"request", "a.php:1", []string{"GET /apps"}, ""}},
			"GET /apps | PUT /apps/{id}",
		},
		"the address on the line after the word": {
			[]File{{"a.py", "urls = [\n    under(\n        '^api/',\n        [\n            to(\n                '^me/$',\n                x,\n            ),\n            to(r'^$', y),\n        ],\n    ),\n]\n"}},
			[]lesson{{"group", "a.py:3", []string{"api"}, ""}, {"request", "a.py:6", []string{"ANY /api/me"}, ""}},
			"ANY /api/me | ANY /api",
		},
		"a word outside of the blocks of its file": {
			[]File{{"a.py", "things.add('notes', N)\nurls = [\n    under('api/', [\n        to('me/', x),\n    ]),\n]\n"}},
			[]lesson{{"request", "a.py:1", []string{"GET /api/notes"}, ""}, {"group", "a.py:3", []string{"api"}, ""}, {"request", "a.py:4", []string{"ANY /api/me"}, ""}},
			"GET /api/notes | ANY /api/me",
		},
		"a block that is written as a request": {
			[]File{{"a.py", "urls = [\n    to('shop/', [\n        to('me/', x),\n    ]),\n    to('all/', x),\n]\n"}},
			[]lesson{{"group", "a.py:2", []string{"shop"}, ""}, {"request", "a.py:3", []string{"ANY /shop/me"}, ""}},
			"ANY /shop/me | ANY /all",
		},
		"each folder gives its name": {
			[]File{{"apps/shop/a.php", "#[Api(verb: 'GET', url: '/v1/items')]\n"}, {"apps/mail/b.php", "#[Api(verb: 'POST', url: '/v1/send')]\n"}},
			[]lesson{{"request", "apps/shop/a.php:1", []string{"GET /open/apps/shop/v1/items"}, ""}},
			"GET /open/apps/shop/v1/items | POST /open/apps/mail/v1/send",
		},
		"a list of records": {
			[]File{{"routes.php", "return [\n  [\n    'name' => 'a#b',\n    'url' => '/s/{token}',\n    'verb' => 'GET',\n  ],\n  ['url' => '/s', 'verb' => 'POST'],\n];\nask(['url' => '/no', 'verb' => 'GET']);\n"}},
			[]lesson{{"request", "routes.php:4", []string{"GET /shop/s/{token}"}, ""}},
			"GET /shop/s/{token} | POST /shop/s",
		},
		"an object given to a call": {
			[]File{{"a.js", "app.route({ method: 'GET', url: '/a', handler })\napp.route({\n  method: 'POST',\n  url: '/b',\n})\n"}},
			[]lesson{{"request", "a.js:1", []string{"GET /a"}, ""}},
			"GET /a | POST /b",
		},
		"blocks and a key that change what goes before": {
			[]File{{"apps/shop/routes.php", "return [\n  'open' => [\n    ['url' => '/a', 'verb' => 'GET'],\n    ['url' => '/b', 'verb' => 'GET', 'root' => '/all'],\n  ],\n  'pages' => [\n    ['url' => '/c', 'verb' => 'GET'],\n    ['url' => '/d', 'verb' => 'GET', 'root' => ''],\n  ],\n];\n"}, {"apps/mail/routes.php", "return [\n  'open' => [\n    ['url' => '/e', 'verb' => 'POST'],\n  ],\n];\n"}},
			[]lesson{{"group", "apps/shop/routes.php:2", []string{"v2/apps/shop"}, ""}, {"group", "apps/shop/routes.php:6", []string{"page/apps/shop"}, ""}, {"request", "apps/shop/routes.php:3", []string{"GET /v2/apps/shop/a"}, ""}, {"request", "apps/shop/routes.php:4", []string{"GET /v2/all/b"}, ""}},
			"GET /v2/apps/shop/a | GET /v2/all/b | GET /page/apps/shop/c | GET /page/d | POST /v2/apps/mail/e",
		},
		"a gap that changes in each function": {
			[]File{{"a.js", "one = (app, name) => {\n\tpage(app, `/${name}/:slug`, x);\n\tpage(app, `/${name}`, x);\n};\ntwo = (app, name) => {\n\tpage(app, `/${name}`, x);\n};\n"}},
			[]lesson{{"request", "a.js:2", []string{"GET /user/{slug}"}, ""}, {"request", "a.js:6", []string{"GET /tags"}, ""}},
			"GET /user/{slug} | GET /user | GET /tags",
		},
		"a function whose name has a verb is not the method": {
			[]File{{"a.js", "page(app, '/one', admin.getOne);\npage(app, '/two', admin.settings);\npage(app, '/three', admin.post);\n"}},
			[]lesson{{"request", "a.js:1", []string{"GET /one"}, ""}},
			"GET /one | GET /two | GET /three",
		},
		"annotations over a class": {
			[]File{{"A.kt", "@Area(\"/shop\")\n@Other\nclass Shop {\n    @OnGet(\"/items/{id}\")\n    fun item() {}\n    @OnPost(\"/items\")\n    @Locked\n    fun add() {}\n}\n"}},
			[]lesson{{"group", "A.kt:1", []string{"shop"}, ""}, {"request", "A.kt:4", []string{"GET /shop/items/{id}"}, ""}},
			"GET /shop/items/{id} | POST /shop/items",
		},
		"words without quotes": {
			[]File{{"a.proto", "service Cart {\n  rpc AddItem(Item) returns (Empty) {}\n  rpc Empty(User) returns (Empty) {}\n}\n"}},
			[]lesson{{"group", "a.proto:1", []string{"/shop.Cart"}, ""}, {"request", "a.proto:2", []string{"POST /shop.Cart/AddItem"}, ""}},
			"POST /shop.Cart/AddItem | POST /shop.Cart/Empty",
		},
		"files that hang from another": {
			[]File{
				{"src/index.js", "router.use('/api/users', require('./users')());\nrouter.use('/api/posts', require('./posts')());\nrouter.use('/api', check);\n"},
				{"src/users.js", "declare(router, 'get', '/', x);\n"}, {"src/posts/index.js", "declare(router, 'get', '/:id', x);\nrouter.use('/:id/notes', require('./notes'));\n"}, {"src/posts/notes.js", "declare(router, 'post', '/', x);\n"},
			},
			[]lesson{{"under", "src/index.js:1", []string{"/api/users"}, "src/users.js"}, {"request", "src/users.js:1", []string{"GET /api/users"}, ""}},
			"GET /api/users | GET /api/posts/{id} | POST /api/posts/{id}/notes",
		},
		"files that are named without their folder": {
			[]File{
				{"conf/routes.rb", "space :api do\n  load_from(:people)\nend\nload_from(:admin)\n"}, {"conf/routes/people.rb", "get '/me', to: 'x'\n"}, {"conf/routes/admin.rb", "get '/all', to: 'x'\n"},
			},
			[]lesson{{"group", "conf/routes.rb:1", []string{"/api"}, ""}, {"under", "conf/routes.rb:2", []string{"/api"}, "conf/routes/people.rb"}, {"request", "conf/routes/people.rb:1", []string{"GET /api/me"}, ""}},
			"GET /api/me | GET /all",
		},
		"a value that only the example gives": {
			[]File{{"a.js", "page(app, `/${name}/users`, x);\npage(app, `/${name}/${part}`, x);\n"}},
			[]lesson{{"request", "a.js:1", []string{"GET /admin/users"}, ""}},
			"GET /admin/users | GET /admin/{part}",
		},
		"two addresses for each line": {
			[]File{{"a.js", "page(app, '/login', x);\npage(app, '/about', x);\n"}, {"b.js", "page(app, `/${name}/x`, x);\n"}, {"c.js", "page(app, `/${name}/x`, x);\n"}},
			[]lesson{{"request", "a.js:1", []string{"GET /login", "GET /api/login"}, ""}, {"request", "b.js:1", []string{"GET /b/x", "GET /api/b/x"}, ""}, {"request", "c.js:1", []string{"GET /c/x", "GET /api/c/x"}, ""}},
			"GET /login | GET /api/login | GET /about | GET /api/about | GET /b/x | GET /api/b/x | GET /c/x | GET /api/c/x",
		},
		"the receiver tells one get from another": {
			[]File{{"a.ts", "router.get('/orders', list);\ncache.get('/orders');\nthis.router.put('/orders/:id', change);\n"}},
			[]lesson{{"request", "a.ts:1", []string{"GET /orders"}, ""}},
			"GET /orders | PUT /orders/{id}",
		},
	} {
		var known []Form
		for _, l := range c.lessons {
			var err error
			if known, err = Learn(c.files, known, l.kind, l.site, l.says, l.covers); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		var got []string
		for _, r := range Apply(c.files, known).Routes {
			text := r.Method + " " + r.Path
			for _, a := range r.Access {
				text += " " + a.Text
			}
			got = append(got, text)
		}
		if strings.Join(got, " | ") != c.want {
			t.Errorf("%s:\n got %s\nwant %s\n%+v", name, strings.Join(got, " | "), c.want, known)
		}
	}
}

func TestAnExampleThatDoesNotSayItIsRefused(t *testing.T) {
	files := []File{{"a.js", "// declare('get', '/old')\nstart(3000);\ndeclare('get', '/orders');\n"}}
	for _, l := range []lesson{
		{"request", "a.js:1", []string{"GET /old"}, ""}, {"request", "a.js:2", []string{"GET /orders"}, ""}, {"request", "a.js:3", []string{"/orders"}, ""},
		{"request", "b.js:1", []string{"GET /x"}, ""}, {"access", "a.js:3", []string{"isAdmin"}, ""}, {"under", "a.js:3", []string{"/shop"}, "src/other"}, {"group", "a.js:3", []string{"C:/Program Files/Git/orders"}, ""}, {"thing", "a.js:3", []string{"x"}, ""},
	} {
		if _, err := Learn(files, nil, l.kind, l.site, l.says, l.covers); err == nil {
			t.Errorf("%+v was accepted", l)
		}
	}
}

func TestWhatIsNotWrittenAsTextIsTold(t *testing.T) {
	files := []File{{"a.js", "declare('get', '/orders');\ndeclare('get', base + '/x');\n"}}
	known, err := Learn(files, nil, Request, "a.js:1", []string{"GET /orders"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := Apply(files, known); len(got.Routes) != 1 || !slices.Equal(got.Unclear, []string{"a.js:2"}) {
		t.Errorf("%+v", got)
	}
}
