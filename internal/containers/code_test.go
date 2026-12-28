package containers

import (
	"testing"
	"testing/fstest"
)

func TestCode(t *testing.T) {
	root := fstest.MapFS{}
	for name, text := range map[string]string{
		"compose.yml": `services:
  vote:
    build: ./vote
    depends_on: [redis]
  worker:
    build:
      context: ./worker
  shop:
    image: php:8-fpm
    volumes:
      - ./shop:/app
  result:
    build: ./result
  seed:
    build: .
  one:
    build: ./both
  two:
    build: ./both
  redis:
    image: redis:alpine
  db:
    image: postgres:15
    volumes:
      - ./start:/start
`,
		"vote/app.py":              "import os\ng.redis = Redis(host=\"redis\", db=0)\n",
		"worker/Program.cs":        "var a = OpenDb(\"Server=db;Username=x;Password=invented;\");\nvar b = OpenRedisConnection(\"redis\");\n",
		"shop/config.php":          "<?php\n'host' => env('DB_HOST', 'db'),\n",
		"result/server.js":         "// http://worker/\nconst routes = { \"worker\": 1 }, url = 'vote', max = { shop: 1000 }\nlet redis = db.from('db')\nserver.on('seed')\nconnect('vote')\n",
		"result/tests/ask.js":      "fetch('http://vote/')\n",
		"result/node_modules/x.js": "fetch('http://vote/')\n",
		"start/fill.sh":            "curl http://vote/\n",
		"both/run.sh":              "curl http://vote/\n",
		"seed.sh":                  "curl http://vote/\n",
	} {
		root[name] = &fstest.MapFile{Data: []byte(text)}
	}
	got := map[string]string{}
	for _, c := range Read(root).Containers {
		for _, l := range c.Links {
			if !l.Waits {
				got[c.ID+" "+l.To] = l.Site
			}
		}
	}
	want := map[string]string{"vote redis": "vote/app.py:2", "worker db": "worker/Program.cs:1", "worker redis": "worker/Program.cs:2", "shop db": "shop/config.php:2", "seed vote": "seed.sh:1"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	for k, v := range got {
		if want[k] == "" {
			t.Errorf("%s is invented (%s)", k, v)
		}
	}
}
