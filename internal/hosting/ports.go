package hosting

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Scan struct {
	Server  string   `json:"server"`
	IP      string   `json:"ip"`
	Others  int      `json:"others"`
	Private bool     `json:"private"`
	Tried   int      `json:"tried"`
	Total   int      `json:"total"`
	Open    []Open   `json:"open"`
	Notes   []string `json:"notes"`
	Done    bool     `json:"done"`
}

type Open struct {
	Port       int    `json:"port"`
	NoPassword bool   `json:"noPassword"`
	Is         string `json:"is"`
	Version    string `json:"version"`
	Usual      string `json:"usual"`
}

func (o Open) Service() (name string, guess bool) {
	if o.Is != "" {
		return o.Is, false
	}
	return o.Usual, o.Usual != ""
}

const (
	lastPort    = 65535
	atOnce      = 300
	refusedNote = "The server stopped answering this computer in the middle: a firewall has refused it, and there can be more ports open. Let the address of this computer through, and try again."
	tooMany     = 1000
	greetTime   = 1500 * time.Millisecond
)

var usual = map[int]string{21: "FTP", 22: "SSH", 23: "Telnet", 25: "SMTP", 53: "DNS", 80: "HTTP", 110: "POP3", 143: "IMAP", 443: "HTTPS", 445: "SMB", 465: "SMTP", 587: "SMTP",
	993: "IMAP", 995: "POP3", 1433: "SQL Server", 1521: "Oracle", 2375: "Docker", 2376: "Docker", 3306: "MySQL", 3389: "Remote Desktop", 5432: "PostgreSQL", 5672: "RabbitMQ", 5900: "VNC", 5984: "CouchDB",
	6379: "Redis", 8080: "HTTP", 8443: "HTTPS", 9200: "Elasticsearch", 11211: "Memcached", 15672: "RabbitMQ", 27017: "MongoDB"}

var ErrFront = errors.New("its ports are not the ones of the server")

func Prepare(ctx context.Context, names Names, server string) (*Scan, error) {
	h := Look(ctx, names, []string{server})[server]
	if len(h.IPs) == 0 {
		return nil, fmt.Errorf("%s: %s", server, h.Unknown)
	}
	if f := h.Another(); f != "" {
		return nil, fmt.Errorf("%s answers from %s: %w. Give the address of the server itself", server, f, ErrFront)
	}
	if !h.Private && len(h.Parties) == 0 {
		return nil, fmt.Errorf("%s: %s, so it cannot be told whether it is the server or someone in front. Nothing was tried", server, h.Unknown)
	}
	return &Scan{Server: server, IP: h.IPs[0], Others: len(h.IPs) - 1, Private: h.Private, Total: lastPort, Open: []Open{}, Notes: []string{}}, nil
}

func (s Scan) Knock(ctx context.Context, each func(Scan)) Scan {
	return s.knock(ctx, order(), time.Second, each)
}

func order() []int {
	r := make([]int, 0, lastPort)
	for p := range usual {
		r = append(r, p)
	}
	slices.Sort(r)
	for p := 1; p <= lastPort; p++ {
		if usual[p] == "" {
			r = append(r, p)
		}
	}
	return r
}

func (s Scan) knock(ctx context.Context, ports []int, patience time.Duration, each func(Scan)) Scan {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	s.Total = len(ports)
	next, found, tried := make(chan int), make(chan Open), make(chan struct{})
	var wait sync.WaitGroup
	for range atOnce {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for p := range next {
				if o, ok := s.try(ctx, p, patience); ok {
					found <- o
				}
				tried <- struct{}{}
			}
		}()
	}
	go func() {
		defer close(tried)
		defer wait.Wait()
		defer close(next)
		for _, p := range ports {
			select {
			case next <- p:
			case <-ctx.Done():
				return
			}
		}
	}()
	copied := func() Scan {
		c := s
		c.Open, c.Notes = slices.Clone(s.Open), slices.Clone(s.Notes)
		slices.SortFunc(c.Open, func(x, y Open) int { return x.Port - y.Port })
		return c
	}
	flooded, blocked := false, false
	for going := true; going; {
		select {
		case o := <-found:
			s.Open = append(s.Open, o)
			if len(s.Open) == tooMany {
				flooded = true
				stop()
			}
			each(copied())
		case _, going = <-tried:
			if going {
				if s.Tried++; s.Tried%1000 == 0 {
					each(copied())
				}
				if s.Tried%5000 == 0 && !blocked && s.refused(ctx, patience) {
					blocked = true
					stop()
				}
			}
		}
	}
	switch {
	case flooded:
		s.Notes = append(s.Notes, "It answers at almost every port: a firewall is answering in place of the server, and which ones are really open cannot be known.")
	case blocked:
		s.Notes = append(s.Notes, refusedNote)
	case ctx.Err() != nil:
		s.Notes = append(s.Notes, "It was stopped before finishing.")
	case len(s.Open) == 0:
		s.Notes = append(s.Notes, "No port answered. There can be a firewall that refuses this computer.")
	case s.refused(ctx, patience):
		s.Notes = append(s.Notes, refusedNote)
	}
	s.Done = true
	return copied()
}

func (s *Scan) refused(ctx context.Context, patience time.Duration) bool {
	some := slices.Clone(s.Open)
	slices.SortStableFunc(some, func(x, y Open) int { return webPort(x.Port) - webPort(y.Port) })
	some = some[:min(len(some), 6)]
	answers := make(chan bool, len(some))
	for _, o := range some {
		go func() {
			c, err := (&net.Dialer{Timeout: 3 * patience}).DialContext(ctx, "tcp", net.JoinHostPort(s.IP, strconv.Itoa(o.Port)))
			if err == nil {
				c.Close()
			}
			answers <- err == nil
		}()
	}
	there := 0
	for range some {
		if <-answers {
			there++
		}
	}
	return ctx.Err() == nil && 2*there < len(some)
}

func webPort(port int) int {
	if port == 80 || port == 443 {
		return 1
	}
	return 0
}

func (s *Scan) try(ctx context.Context, port int, patience time.Duration) (Open, bool) {
	c, err := (&net.Dialer{Timeout: patience}).DialContext(ctx, "tcp", net.JoinHostPort(s.IP, strconv.Itoa(port)))
	if err != nil {
		return Open{}, false
	}
	defer c.Close()
	o := Open{Port: port, Usual: usual[port]}
	c.SetReadDeadline(time.Now().Add(greetTime))
	b := make([]byte, 256)
	n, _ := c.Read(b)
	o.Is, o.Version = greeting(b[:n])
	c.Close()
	s.greet(ctx, &o, patience)
	return o, true
}

var (
	sshSays   = regexp.MustCompile(`^SSH-[\d.]+-(\S+)`)
	mysqlSays = regexp.MustCompile(`^.{3}\x00\x0a([\w.+:~-]{3,60})\x00`)
	plain     = regexp.MustCompile(`^[\w.+:~-]+$`)
)

func greeting(b []byte) (is, version string) {
	t := string(b)
	if m := sshSays.FindStringSubmatch(t); m != nil && plain.MatchString(m[1]) {
		return "SSH", m[1]
	}
	if len(t) > 2 && t[0] == 0xff && t[1] >= 0xfb && t[1] <= 0xfe {
		return "Telnet", ""
	}
	if len(t) > 5 && t[3] == 0 {
		if m := mysqlSays.FindStringSubmatch(strings.ToValidUTF8(strings.ReplaceAll(t[:3], "\n", " ")+t[3:], "?")); m != nil {
			if strings.Contains(m[1], "MariaDB") {
				return "MariaDB", m[1]
			}
			return "MySQL", m[1]
		}
		if t[4] == 0xff {
			return "MySQL", ""
		}
	}
	for _, s := range []struct{ begins, has, is string }{{"RFB ", "", "VNC"}, {"220", "FTP", "FTP"}, {"220", "SMTP", "SMTP"}, {"+OK", "", "POP3"}, {"* OK", "", "IMAP"}} {
		if strings.HasPrefix(t, s.begins) && strings.Contains(strings.ToUpper(t), s.has) {
			return s.is, ""
		}
	}
	return "", ""
}
