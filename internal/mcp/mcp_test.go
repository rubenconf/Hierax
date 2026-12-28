package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestConfigured(t *testing.T) {
	files := map[string]string{
		".mcp.json": `{"mcpServers": {
  "browser": {"command": "npx", "args": ["-y", "@shop/browser-mcp@latest"]},
  "tickets": {"command": "/usr/bin/uvx", "args": ["tickets-mcp==1.2.0", "--token", "invented-1"], "env": {"TICKETS_TOKEN": "invented-2", "MODE": "x"}},
  "docs": {"type": "http", "url": "https://user:invented-3@docs.example.com/s/invented-4/mcp", "headers": {"Authorization": "Bearer ${DOCS_TOKEN}"}}
}}`,
		".vscode/mcp.json": "{\n  // the same one\n  \"servers\": {\"browser\": {\"command\": \"npx\", \"args\": [\"@shop/browser-mcp@latest\"]}}\n}",
		"mcp.json":         `not json`,
	}
	got := Configured(func(name string) string { return files[name] })
	if len(got) != 3 {
		t.Fatalf("servers = %+v", got)
	}
	browser, docs, tickets := got[0], got[1], got[2]
	if browser.Runs != "npx @shop/browser-mcp@latest" || !browser.Loose || browser.Site != ".mcp.json:2" || !browser.Assistant {
		t.Errorf("browser = %+v", browser)
	}
	if docs.Host != "docs.example.com" || len(docs.Written) != 0 || docs.Keys[0] != "Authorization" {
		t.Errorf("docs = %+v", docs)
	}
	if tickets.Runs != "uvx tickets-mcp==1.2.0" || tickets.Loose || strings.Join(tickets.Written, " ") != "TICKETS_TOKEN" {
		t.Errorf("tickets = %+v", tickets)
	}
	if b, _ := json.Marshal(got); strings.Contains(string(b), "invented") {
		t.Errorf("a value is kept: %s", b)
	}
}
