package panel

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hierax/internal/docs"
	"hierax/internal/drawing"
)

func TestDocsReachTheMap(t *testing.T) {
	project := t.TempDir()
	os.WriteFile(filepath.Join(project, "server.js"), []byte("const express = require('express');\nconst app = express();\napp.get('/x', async (req, res) => {\n  const r = await fetch('https://api.stock.example/v1/items');\n  res.json(await r.json());\n});\n"), 0o600)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	p := New(l, "")
	p.Analyze(project)
	for i := 0; i < 200 && p.phase() != "ready"; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := p.LookAtDocs(t.Context(), asked{Name: "api.other.example"}); err == nil {
		t.Error("only what the project uses is looked for")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sheets = map[string]docs.Use{"api.stock.example": {Sheet: *docs.Read("openapi: 3.0.0\npaths:\n  /v1/items:\n    get:\n      deprecated: true\n    post:\n      summary: x\n")}}
	all := p.connections()
	if len(all) != 1 || all[0].Docs == nil || all[0].Docs.Used[0] != 0 {
		t.Fatalf("connections = %+v", all)
	}
	if text := drawing.DocsText(all[0]); !strings.Contains(text, "1 of 2 used") || !strings.Contains(text, "DEPRECATED") || !strings.Contains(text, "- POST /v1/items") {
		t.Error(text)
	}
	for _, n := range p.system().Nodes {
		if n.ID == "exit-api.stock.example" {
			if n.Role != "1 of 2 used" || len(n.Inside) != 2 || n.Inside[0].Parts[1] != "- used, deprecated" || n.Inside[1].Kind != "external" {
				t.Errorf("piece = %+v", n)
			}
			return
		}
	}
	t.Error("the API is not on the map")
}
