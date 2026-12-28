package hosting

import (
	"context"
	"encoding/binary"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func answers(t *testing.T, to func(said string) string) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				b := make([]byte, 256)
				n, _ := c.Read(b)
				c.Write([]byte(to(string(b[:n]))))
			}()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

func only(when, answer string) func(string) string {
	return func(said string) string {
		if strings.HasPrefix(said, when) {
			return answer
		}
		return ""
	}
}

func TestGreet(t *testing.T) {
	mongo := func(said string) string {
		if len(said) < 21 || int(binary.LittleEndian.Uint32([]byte(said))) != len(said) || int(binary.LittleEndian.Uint32([]byte(said[21:]))) != len(said)-21 {
			return ""
		}
		return "\x40\x00\x00\x00\x01\x00\x00\x00" + said[4:8] + said[12:16] + "more"
	}
	safe := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Server", "Tomcat") }))
	safe.Config.ErrorLog = log.New(io.Discard, "", 0)
	safe.StartTLS()
	defer safe.Close()
	want := map[int]Open{
		answers(t, only("\x00\x00\x00\x08\x04\xd2\x16\x2f", "N")):        {Is: "PostgreSQL"},
		answers(t, only("PING", "+PONG\r\n")):                            {Is: "Redis", NoPassword: true},
		answers(t, only("PING", "-NOAUTH Authentication required.\r\n")): {Is: "Redis"},
		answers(t, mongo): {Is: "MongoDB"},
		answers(t, func(string) string { return "HTTP/1.1 400 Bad Request\r\n\r\n" }):              {Is: "HTTP"},
		answers(t, func(string) string { return "HTTP/1.1 200 OK\r\nServer: nginx/1.25\r\n\r\n" }): {Is: "HTTP", Version: "nginx/1.25"},
		int(safe.Listener.Addr().(*net.TCPAddr).AddrPort().Port()):                                 {Is: "HTTPS", Version: "Tomcat"},
		answers(t, func(string) string { return "Not understood" }):                                {},
	}
	for asked, x := range map[string][2]string{"version": {"VERSION 1.6.2\r\n", "Memcached"}, "\x12\x01": {"\x04\x01\x00\x2b", "SQL Server"}, "AMQP": {"\x01\x00\x00\x00\x00\x01\xf0\x00\x0a\x00\x0a\x00\x09", "RabbitMQ"},
		"\x03\x00\x00\x13": {"\x03\x00\x00\x13\x0e\xd0\x00\x00", "Remote Desktop"}, "\x00\x00\x00\x68\xfeSMB": {"\x00\x00\x00\xf8\xfeSMB\x40", "SMB"}, "HEAD": {"HTTP/1.1 404 Not Found\r\nServer: Docker/24.0 (linux)\r\n\r\n", "Docker"}} {
		w := Open{Is: x[1]}
		if x[1] == "Docker" {
			w.Version = "Docker/24.0 (linux)"
		}
		want[answers(t, only(asked, x[0]))] = w
	}
	for usual, want := range map[string]string{"": "HTTP", "Docker": "", "HTTP": "HTTP"} {
		if o := (Open{Usual: usual}); true {
			if o.asWeb("HTTP", "HTTP/1.1 200 OK\r\n\r\n"); o.Is != want {
				t.Errorf("a web where %q usually is: %q", usual, o.Is)
			}
		}
	}
	var ports []int
	for p := range want {
		ports = append(ports, p)
	}
	r := Scan{IP: "127.0.0.1"}.knock(context.Background(), ports, 500*time.Millisecond, func(Scan) {})
	if len(r.Open) != len(want) {
		t.Fatalf("%+v", r)
	}
	for _, o := range r.Open {
		if w := want[o.Port]; o.Is != w.Is || o.NoPassword != w.NoPassword || o.Version != w.Version {
			t.Errorf("got %+v, want %+v", o, w)
		}
	}
	if !prints(9100) || prints(9200) {
		t.Error("the printers are not greeted, and Elasticsearch is not one")
	}
}
