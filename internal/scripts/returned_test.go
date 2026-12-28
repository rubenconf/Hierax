package scripts

import (
	"strings"
	"testing"
)

func TestAFunctionThatGivesBackARouter(t *testing.T) {
	r := Read([]File{
		{"paths.js", "const BASE = '/shop/api'\nmodule.exports = { BASE }"},
		{"main.js", "const express = require('express')\nconst { BASE } = require('./paths')\nmodule.exports = () => {\n  const top = express('main')\n  top.later(BASE, require('./xq'))\n  top.use('/panel', check, require('./zw')())\n  return top\n}"},
		{"xq/index.js", "module.exports = require('./in')"},
		{"xq/in.js", "const express = require('express')\nconst fk = require('../fk')\nmodule.exports = function setup() {\n  const one = express('x')\n  one.use('/notes', fk())\n  return one\n}"},
		{"fk.js", "const express = require('express')\nmodule.exports = function () {\n  const two = express.Router('y')\n  two.get('/:id', (req, res) => res.json(1))\n  return two\n}"},
		{"zw.js", "const express = require('express')\nmodule.exports = () => {\n  const three = express()\n  three.post('/save', (req, res) => res.json(1))\n  return three\n}"},
	})
	var got []string
	for _, x := range r.Routes {
		got = append(got, x.Method+" "+x.Path)
	}
	if s := strings.Join(got, " | "); s != "POST /panel/save | GET /shop/api/notes/:id" {
		t.Error(s)
	}
}
