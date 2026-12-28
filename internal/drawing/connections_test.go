package drawing

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"hierax/internal/code"
	"hierax/internal/network"
	"hierax/internal/web"
)

func shopWithServices(t *testing.T) (*Facts, *code.Result) {
	t.Helper()
	files := fstest.MapFS{}
	for name, text := range map[string]string{
		"api/server.js": `const express = require('express');
const { StreamableHTTPClientTransport } = require('@modelcontextprotocol/sdk/client/streamableHttp.js');
const app = express();
app.get('/api/orders', async (q, r) => { r.json(await fetch('https://api.stock.example/items')); });
app.post('/api/chat', async (q, r) => { const t = new StreamableHTTPClientTransport(new URL('https://tickets.example.com/mcp')); r.end(); });`,
		"web/App.vue": "<template><b>x</b></template>\n<script setup>\nfetch('https://api.weather.example/today', { method: 'POST' });\nfetch(`${import.meta.env.VITE_API_URL}/orders`);\n</script>",
		".mcp.json":   `{"mcpServers": {"browser": {"command": "npx", "args": ["browser-mcp@latest"], "env": {"BROWSER_KEY": "invented"}}}}`,
	} {
		files[name] = &fstest.MapFile{Data: []byte(text)}
	}
	r, err := code.AnalyzeFS(t.Context(), files)
	if err != nil {
		t.Fatal(err)
	}
	return FromCode(r, "shop"), r
}

func TestEachServiceIsCalledByWhoCallsIt(t *testing.T) {
	h, r := shopWithServices(t)
	d := h.OfSystem("shop", nil, r.Reach, nil, Hosting{})
	callers := func(to string) (names []string) {
		for _, f := range d.Flows {
			if f.To == to {
				names = append(names, nodeOf(d, f.From).Name)
			}
		}
		return names
	}
	for to, want := range map[string]string{"exit-api.stock.example": "/api/orders", "exit-api.weather.example": "Frontend code", "mcp-tickets.example.com": "/api/chat"} {
		if got := callers(to); !slices.Equal(got, []string{want}) {
			t.Errorf("%s is called by %q", to, got)
		}
	}
	for _, id := range []string{"exit-tickets.example.com", "exit-VITE_API_URL", "mcp-browser"} {
		if nodeOf(d, id) != nil {
			t.Errorf("%s is not a service of the application", id)
		}
	}
}

func TestConnections(t *testing.T) {
	h, r := shopWithServices(t)
	list := h.Connections(r.Reach, nil)
	var got []string
	for _, c := range list {
		line := c.Kind + " " + c.Name
		for _, a := range c.Asks {
			line += " " + askText(a)
		}
		got = append(got, line)
	}
	slices.Sort(got)
	want := []string{"api api.stock.example GET /items", "api api.weather.example POST /today", "assistant browser", "mcp tickets.example.com", "other VITE_API_URL GET /orders"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if b, _ := json.Marshal(list); strings.Contains(string(b), "invented") {
		t.Error("a value is told")
	}
	text := h.MCPText()
	for _, says := range []string{"tickets.example.com", "browser: npx browser-mcp@latest; its version is not fixed", "the value of BROWSER_KEY is written in the file"} {
		if !strings.Contains(text, says) {
			t.Errorf("%q is missing in %s", says, text)
		}
	}
	if can := h.Strangers(h.OfSystem("shop", nil, r.Reach, nil, Hosting{}), nil, nil, Hosting{}).Text(); !strings.Contains(can, "/api/chat, which uses the MCP server tickets.example.com") {
		t.Error(can)
	}
}

func TestWhatAWebAsksOthersFor(t *testing.T) {
	text := HostingText(Hosting{Web: "shop.example", Others: []web.Other{{Host: "api.maps.example", How: web.Asks, SeenIn: "/app.js", Asks: []network.Ask{{Method: "GET", Path: "/v1/places", Site: "/app.js"}}}}})
	if !strings.Contains(text, "api.maps.example: its scripts ask it for data") || !strings.Contains(text, "GET /v1/places (/app.js)") {
		t.Error(text)
	}
}
