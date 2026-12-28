package scripts

import (
	"reflect"
	"testing"
)

func TestWhatIsSent(t *testing.T) {
	got := Asks([]File{
		{"a.ts", `const api = axios.create({ baseURL: 'https://api.pay.example', headers: { Authorization: k, Accept: 'x' } });
export async function pay(user, total) {
  const order = { email: user.email, card: { number: n, name: 'invented' } };
  api.post('/charge', { ...order, total });
  fetch('https://api.mail.example/send?lang=es&key=invented', { method: 'POST', headers: { 'X-Api-Key': k }, body: JSON.stringify({ to: user.email, text }), credentials: 'include' });
  api.get('/list', { params: { page: 1 } });
  api.put('/user', user);
}`},
		{"b.py", "import requests\ndef go(user):\n    requests.post('https://api.crm.example/x', json={'email': user.email, 'age': 3}, headers={'Authorization': 'invented'})\n"},
		{"c.ts", "import OpenAI from 'openai';\nconst ai = new OpenAI();\nai.chat.completions.create({ model: 'x', messages: all });"},
	})
	var lines []string
	for _, a := range got {
		if a.Path != "create" {
			lines = append(lines, a.Path+" | "+a.Sends+" | "+a.Keys)
		}
	}
	want := []string{
		"/charge | email, card.number, card.name, total | Authorization",
		"/send | lang, key, to, text | X-Api-Key, cookies",
		"/list | page | Authorization",
		"/user | user | Authorization",
		"/x | email, age | Authorization",
		"chat.completions.create | model, messages | ",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("%q", lines)
	}
}

func TestToolsThatAreCalled(t *testing.T) {
	got := Servers([]File{
		{"a.ts", `import { x } from '@modelcontextprotocol/client';
const files = new StdioClientTransport({ command: 'npx', args: ['-y', '@shop/files', './invoices', '--token', 'invented'] });
await client.callTool({ name: 'read_invoice', arguments: { id, year: 2 } });`},
		{"b.py", "from mcp import ClientSession\nawait session.call_tool('search', {'text': q})\n"},
		{"c.py", "from mcp.client.sse import sse_client\na = sse_client('https://a.example/mcp')\nb = sse_client('https://b.example/mcp')\nawait session.call_tool(chosen, arguments={'q': 1})\n"},
	})
	calls := map[string]string{}
	for _, s := range got {
		for _, c := range s.Calls {
			calls[s.Name] += c.Tool + "(" + c.Sends + ")"
		}
		if s.Name == "@shop/files" && !reflect.DeepEqual(s.Opens, []string{"./invoices"}) {
			t.Errorf("opens = %q", s.Opens)
		}
	}
	want := map[string]string{"@shop/files": "read_invoice(id, year)", "Server not known": "search(text)a tool decided at run time(q)"}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("%q", calls)
	}
}
