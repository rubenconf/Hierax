package network

import (
	"strings"
	"testing"
)

func trait(s Server, topic string) Trait {
	for _, r := range s.Traits {
		if r.Topic == topic {
			return r
		}
	}
	return Trait{}
}

func TestRead_encrypted(t *testing.T) {
	r := Read([]File{
		{"src/House.h", "struct Options {\n    int port{18'443};\n};"},
		{"src/Certificate.cpp", "mbedtls_x509write_crt_init(&c);"},
		{"src/House.cpp", `// server.Get("/commented", nothing);
httplib::SSLServer server;
server.set_payload_max_length(100);
if (!sameKey(q.get_param_value("k"), key)) { r.status = forbidden; }
server.Post("/api/photo", save);
port = server.bind_to_any_port(ip);
auto url = std::format("https://{}:{}/?k={}", ip, port, key);`},
	}, "10.0.0.7")
	if len(r) != 1 {
		t.Fatalf("servers = %+v", r)
	}
	s := r[0]
	if s.Template != "https://{ip}:18443/?k={key}" || s.Address != "https://10.0.0.7:18443/?k={key}" || !s.Encrypted {
		t.Errorf("address = %s, %s", s.Template, s.Address)
	}
	if len(s.Requests) != 1 || s.Requests[0] != (Request{"POST", "/api/photo", "", "src/House.cpp:5"}) {
		t.Errorf("requests = %+v", s.Requests)
	}
	for topic, where := range map[string]string{"Port": "src/House.h:2", "Certificate": "src/Certificate.cpp:1", "Access key": "src/House.cpp:4", "Maximum size": "src/House.cpp:3"} {
		if x := trait(s, topic); !x.Found || x.Site != where {
			t.Errorf("%s = %+v", topic, x)
		}
	}
	if trait(s, "Maximum time").Found {
		t.Error("there is no time limit, and it is said")
	}
}

func TestRead_unencrypted(t *testing.T) {
	r := Read([]File{
		{"a.js", "const app = express();\napp.get('/list', f);\napp.listen(3000);"},
		{"b.py", "s = HTTPServer(('127.0.0.1', 8000), H)"},
		{"c.js", "fetch('https://other.example/x')"},
	}, "10.0.0.7")
	if len(r) != 2 {
		t.Fatalf("servers = %+v", r)
	}
	if r[0].Encrypted || trait(r[0], "Who can enter").Found || !strings.Contains(strings.Join(r[0].Visible, " "), "Everything that is asked") {
		t.Errorf("unencrypted, everything is seen: %+v", r[0])
	}
	if !strings.HasPrefix(r[1].Address, "http://127.0.0.1:") {
		t.Errorf("only on this computer: %s", r[1].Address)
	}
}
