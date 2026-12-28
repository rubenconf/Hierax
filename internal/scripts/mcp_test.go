package scripts

import (
	"reflect"
	"strings"
	"testing"
)

const toolServer = `import { McpServer } from '@modelcontextprotocol/server';
import { orders } from './orders';
const server = new McpServer({ name: 'shop' });
server.registerTool('delete_order', { inputSchema: {} }, async ({ id }) => orders.remove(id));
server.tool('list_orders', async () => []);`

func toolsOf(files ...File) (r []string) {
	x := Read(files)
	if x == nil {
		return nil
	}
	for _, t := range x.Routes {
		if t.Method == Tool {
			access := ""
			for _, n := range t.Access {
				access += " " + n.Text
			}
			r = append(r, t.Path+access)
		}
	}
	return r
}

func TestToolsOffered(t *testing.T) {
	for name, x := range map[string]struct {
		files []File
		want  []string
	}{
		"nothing says how it is served": {[]File{{"tools.ts", toolServer}}, []string{"mcp/delete_order", "mcp/list_orders"}},
		"only on this computer": {[]File{{"tools.ts", toolServer + "\nserver.connect(new StdioServerTransport());"}},
			[]string{"mcp/delete_order stdio: only the program that starts it", "mcp/list_orders stdio: only the program that starts it"}},
		"on the web, with a key": {[]File{{"tools.ts", toolServer}, {"app.ts", "import x from '@modelcontextprotocol/express';\napp.post('/mcp', requireBearerAuth({}), () => new StreamableHTTPServerTransport({}));"}},
			[]string{"mcp/delete_order requireBearerAuth", "mcp/list_orders requireBearerAuth"}},
		"python": {[]File{{"s.py", "from fastmcp import FastMCP\nmcp = FastMCP('shop')\n@mcp.tool\ndef add(n):\n    pass\n@mcp.tool(name='remove')\ndef r(n):\n    pass\nmcp.run()\n"}},
			[]string{"mcp/add stdio: only the program that starts it", "mcp/remove stdio: only the program that starts it"}},
		"python on the web, with a login": {[]File{{"s.py", "from fastmcp import FastMCP\nmcp = FastMCP('shop', auth=login)\n@mcp.tool\ndef add(n):\n    pass\nmcp.run(transport='http')\n"}},
			[]string{"mcp/add auth of the server"}},
		"another tool that is not of MCP": {[]File{{"a.ts", "box.tool('hammer', () => 1);"}}, nil},
	} {
		if got := toolsOf(x.files...); !reflect.DeepEqual(got, x.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestServersUsed(t *testing.T) {
	got := Servers([]File{
		{"a.ts", `import { x } from '@modelcontextprotocol/client';
const files = new StdioClientTransport({ command: 'npx', args: ['-y', '@shop/files'], env: { FILES_TOKEN: 'invented' } });
const crm = new StreamableHTTPClientTransport(new URL(process.env.CRM_MCP_URL));
query({ options: { mcpServers: { docs: { type: 'http', url: 'https://docs.example.com/mcp' } } } });`},
		{"b.py", `from agents.mcp import MCPServerStdio
client.beta.messages.create(mcp_servers=[{"type": "url", "url": "https://pay.example.com/sse", "name": "pay", "authorization_token": key}])
s = MCPServerStdio(params={"command": "uvx", "args": ["stock==1.0"]})`},
		{"c.ts", "const box = new Client('https://no.example.com');"},
	})
	var names []string
	for _, s := range got {
		names = append(names, s.Name+"="+s.Where()+" "+strings.Join(append(s.Keys, s.Written...), ","))
	}
	want := []string{"@shop/files=npx @shop/files FILES_TOKEN,FILES_TOKEN", "CRM_MCP_URL=decided at run time ", "docs=docs.example.com ", "pay=pay.example.com authorization_token", "stock==1.0=uvx stock==1.0 "}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("%q", names)
	}
}

func TestAParameterIsNotTheVariableOfAnother(t *testing.T) {
	got := Asks([]File{
		{"a.ts", "async function get(url: string) { return fetch(url); }\nfunction other() { const url = new URL('https://api.no.example/x'); return get(url); }\nclass S { constructor() { this.http = axios.create({ baseURL: 'https://api.yes.example' }); } all() { return this.http.get('/all'); } }"},
		{"b.py", "def get(url):\n    return requests.get(url)\ndef other():\n    url = 'https://api.no.example/y'\n    return get(url)\n"},
	})
	want := []Ask{{Method: "GET", Path: "/all", Site: "a.ts:3", Host: "api.yes.example"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

func TestAsks(t *testing.T) {
	got := Asks([]File{
		{"base.ts", "import axios from 'axios';\nconst RATES = 'https://api.rates.example/v2';\nexport const http = axios.create({ baseURL: 'https://api.maps.example/v1' });\nexport const rate = () => fetch(`${RATES}/latest?key=invented`);"},
		{"use.ts", "import { http } from './base';\nimport Stripe from 'stripe';\nconst pay = new Stripe(k);\nhttp.post('/places', p);\nfetch(`${process.env.SEARCH_URL}/find`, { method: 'PUT' });\nfetch('/api/own');\npay.charges.create({});"},
		{"use.py", "import requests\nrequests.delete('https://api.stock.example/items/' + str(n))\n"},
	})
	want := []Ask{
		{Method: "GET", Path: "/v2/latest", Site: "base.ts:4", Sends: "key", Host: "api.rates.example"},
		{Method: "DELETE", Path: "/items/{str}", Site: "use.py:2", Host: "api.stock.example"},
		{Method: "POST", Path: "/v1/places", Site: "use.ts:4", Sends: "p", Host: "api.maps.example"},
		{Method: "PUT", Path: "/find", Site: "use.ts:5", Variable: "SEARCH_URL"},
		{Path: "charges.create", Site: "use.ts:7", Library: "stripe"},
	}
	for i := range got {
		if got[i].Library == "axios" {
			got[i] = Ask{}
		}
	}
	kept := []Ask{}
	for _, a := range got {
		if a != (Ask{}) {
			kept = append(kept, a)
		}
	}
	if !reflect.DeepEqual(kept, want) {
		t.Errorf("%+v", kept)
	}
}
