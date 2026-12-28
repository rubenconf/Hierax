package code

import (
	"context"
	"testing"
	"testing/fstest"
)

func TestOtherLanguagesBesidePHP(t *testing.T) {
	root := fstest.MapFS{}
	for name, text := range map[string]string{
		"quotes/composer.json":    "{}",
		"quotes/app/settings.php": "<?php return [];",
		"quotes/public/index.php": "<?php $app->get('/quote', function () { return 1; });",
		"quotes/public/app.js":    "fetch('/quote')",
		"pay/package.json":        `{"dependencies": {"express": "4"}}`,
		"pay/index.js":            "const express = require('express');\nconst app = express();\napp.post('/pay', (req, res) => res.send('x'));\napp.listen(4000);",
		"stock/main.go":           "package main\nfunc main() { http.HandleFunc(\"/stock\", stock); http.ListenAndServe(\":5000\", nil) }\nfunc stock(w http.ResponseWriter, r *http.Request) {}\n",
		"mail/app.py":             "from flask import Flask\napp = Flask(__name__)\n@app.route('/mail')\ndef mail():\n    return 'x'\n",
	} {
		root[name] = &fstest.MapFile{Data: []byte(text)}
	}
	r, err := AnalyzeFS(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]int{}
	for _, x := range r.Routes {
		paths[x.Path]++
	}
	for _, p := range []string{"/quote", "/pay", "/stock", "/mail"} {
		if paths[p] != 1 {
			t.Errorf("%s appears %d times in %v", p, paths[p], paths)
		}
	}
	if paths["/quotes/app/settings.php"]+paths["/app/settings.php"] > 0 {
		t.Errorf("what is out of the public folder is not published: %v", paths)
	}
	ports := map[string]bool{}
	for _, d := range r.Reach.Doors {
		ports[d.Port] = true
	}
	if !ports["4000"] || !ports["5000"] || r.Languages[0] != "PHP" || len(r.Program.Triggers) < 4 {
		t.Errorf("%v %v %d", ports, r.Languages, len(r.Program.Triggers))
	}
}
