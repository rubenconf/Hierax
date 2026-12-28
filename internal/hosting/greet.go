package hosting

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type hello struct {
	name string
	says []byte
	is   func(answer string) bool
}

const mongoTurn = 7

var hellos = []hello{
	{"PostgreSQL", []byte{0, 0, 0, 8, 4, 210, 22, 47}, func(a string) bool { return a == "S" || a == "N" }},
	{"Redis", []byte("PING\r\n"), func(a string) bool {
		return strings.HasPrefix(a, "+PONG") || strings.HasPrefix(a, "-NOAUTH") || strings.HasPrefix(a, "-DENIED Redis")
	}},
	{"MongoDB", mongoHello(), func(a string) bool {
		return len(a) > 16 && binary.LittleEndian.Uint32([]byte(a[8:])) == mongoTurn && binary.LittleEndian.Uint32([]byte(a[12:])) == mongoMessage
	}},
	{"Memcached", []byte("version\r\n"), func(a string) bool { return strings.HasPrefix(a, "VERSION ") }},
	{"SQL Server", []byte("\x12\x01\x00\x1a\x00\x00\x00\x00\x00\x00\x0b\x00\x06\x01\x00\x11\x00\x01\xff\x00\x00\x00\x00\x00\x00\x02"), func(a string) bool { return strings.HasPrefix(a, "\x04\x01") }},
	{"RabbitMQ", []byte("AMQP\x00\x00\x09\x01"), func(a string) bool {
		return strings.HasPrefix(a, "AMQP") || strings.HasPrefix(a, "\x01\x00\x00") && strings.Contains(a, "\x00\x0a\x00\x0a")
	}},
	{"Remote Desktop", []byte("\x03\x00\x00\x13\x0e\xe0\x00\x00\x00\x00\x00\x01\x00\x08\x00\x03\x00\x00\x00"), func(a string) bool { return len(a) > 5 && strings.HasPrefix(a, "\x03\x00\x00") && a[5] == 0xd0 }},
	{"SMB", smbHello(), func(a string) bool { return len(a) > 8 && a[5:8] == "SMB" }},
	{"HTTP", webHello, isHTTP},
}

var webHello = []byte("HEAD / HTTP/1.0\r\nUser-Agent: Hierax\r\n\r\n")

func isHTTP(a string) bool { return strings.HasPrefix(a, "HTTP/") }

const mongoMessage = 2013

func mongoHello() []byte {
	doc := []byte("\x10hello\x00\x01\x00\x00\x00\x02$db\x00\x06\x00\x00\x00admin\x00\x00")
	n := binary.LittleEndian
	b := n.AppendUint32(nil, uint32(16+4+1+4+len(doc)))
	for _, x := range []uint32{mongoTurn, 0, mongoMessage, 0} {
		b = n.AppendUint32(b, x)
	}
	b = append(b, 0)
	return append(n.AppendUint32(b, uint32(4+len(doc))), doc...)
}

func smbHello() []byte {
	b := make([]byte, 64+36+4)
	copy(b, "\xfeSMB\x40")
	b[14] = 1
	copy(b[64:], []byte{36, 0, 2, 0, 1})
	copy(b[64+36:], []byte{0x02, 0x02, 0x10, 0x02})
	return append([]byte{0, 0, 0, byte(len(b))}, b...)
}

func prints(port int) bool { return port >= 9100 && port <= 9107 || port == 515 }

func (s *Scan) greet(ctx context.Context, o *Open, patience time.Duration) {
	if o.Is != "" || prints(o.Port) {
		return
	}
	first := slices.Clone(hellos)
	slices.SortStableFunc(first, func(x, y hello) int { return usualFirst(y, o.Usual) - usualFirst(x, o.Usual) })
	for _, h := range first {
		a := s.ask(ctx, o.Port, h.says, patience)
		if isHTTP(a) {
			if h.name != "HTTP" {
				a = s.ask(ctx, o.Port, webHello, patience)
			}
			if o.asWeb("HTTP", a); !strings.Contains(a, " 400 ") {
				return
			}
			break
		}
		if h.is(a) {
			o.Is, o.NoPassword = h.name, strings.HasPrefix(a, "+PONG")
			return
		}
	}
	s.greetInside(ctx, o, patience)
}

func usualFirst(h hello, usual string) int {
	if h.name == usual {
		return 1
	}
	return 0
}

func (s *Scan) greetInside(ctx context.Context, o *Open, patience time.Duration) {
	c, err := (&net.Dialer{Timeout: patience}).DialContext(ctx, "tcp", net.JoinHostPort(s.IP, strconv.Itoa(o.Port)))
	if err != nil {
		return
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * greetTime))
	in := tls.Client(c, &tls.Config{InsecureSkipVerify: true})
	if in.HandshakeContext(ctx) != nil {
		return
	}
	if o.Is, o.Version = "", ""; o.Usual == "" {
		o.Is = "Something encrypted"
	}
	b := make([]byte, 1024)
	if slices.Contains([]string{"SMTP", "IMAP", "POP3"}, o.Usual) {
		n, _ := in.Read(b)
		if is, _ := greeting(b[:n]); is != "" {
			o.Is = is
		}
		return
	}
	in.Write(webHello)
	n, _ := in.Read(b)
	if a := string(b[:n]); isHTTP(a) {
		o.asWeb("HTTPS", a)
	}
}

var byWeb = map[string]*regexp.Regexp{"Docker": regexp.MustCompile(`(?im)^(Server: *Docker|Api-Version:)`), "Elasticsearch": regexp.MustCompile(`(?im)^X-elastic-product:`), "CouchDB": regexp.MustCompile(`(?im)^Server: *CouchDB`), "RabbitMQ": nil}

func (o *Open) asWeb(scheme, answer string) {
	o.Is, o.Version = scheme, programOf(answer)
	for name, says := range byWeb {
		if says != nil && says.MatchString(answer) {
			o.Is = name
			return
		}
	}
	if _, known := byWeb[o.Usual]; known {
		o.Is = ""
	}
}

var serverSays = regexp.MustCompile(`(?im)^Server: *([\w./ ()+-]{1,40}?) *\r?$`)

func programOf(answer string) string {
	if m := serverSays.FindStringSubmatch(answer); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func (s *Scan) ask(ctx context.Context, port int, says []byte, patience time.Duration) string {
	c, err := (&net.Dialer{Timeout: patience}).DialContext(ctx, "tcp", net.JoinHostPort(s.IP, strconv.Itoa(port)))
	if err != nil {
		return ""
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(greetTime))
	if _, err := c.Write(says); err != nil {
		return ""
	}
	b := make([]byte, 1024)
	n, _ := c.Read(b)
	return string(b[:n])
}
