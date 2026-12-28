package hosting

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"
)

type book map[string][]string

func (b book) get(k string) ([]string, error) {
	if b[k] == nil {
		return nil, errors.New("not found")
	}
	return b[k], nil
}
func (b book) LookupHost(_ context.Context, n string) ([]string, error) { return b.get("A " + n) }
func (b book) LookupAddr(_ context.Context, n string) ([]string, error) { return b.get("PTR " + n) }
func (b book) LookupTXT(_ context.Context, n string) ([]string, error)  { return b.get("TXT " + n) }
func (b book) LookupCNAME(_ context.Context, n string) (string, error) {
	r, err := b.get("CNAME " + n)
	return strings.Join(r, ""), err
}

var dns = book{
	"A shop.example": {"2606:4700::1", "104.16.0.1"}, "TXT 1.0.16.104.origin.asn.cymru.com": {"13335 | 104.16.0.0/13 | US | arin | "}, "TXT AS13335.asn.cymru.com": {"13335 | US | arin | 2010-07-14 | CLOUDFLARENET - Cloudflare, Inc., US"},
	"A db.example": {"5.9.0.1"}, "TXT 1.0.9.5.origin.asn.cymru.com": {"24940 | 5.9.0.0/16 | DE | ripencc | "}, "TXT AS24940.asn.cymru.com": {"24940 | DE | ripencc | 2002-06-03 | HETZNER-AS - Hetzner Online GmbH, DE"},
	"A files.example": {"3.5.0.1"}, "CNAME files.example": {"d1.cloudfront.net."},
	"A intranet.example": {"10.0.0.4"}, "A lost.example": {"7.7.7.7"},
	"A six.example": {"2001:db8::1"}, "TXT 1.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.8.b.d.0.1.0.0.2.origin6.asn.cymru.com": {"24940 | x"},
}

func TestLook(t *testing.T) {
	hosts := []string{"shop.example", "db.example", "files.example", "intranet.example", "lost.example", "six.example", "none.example"}
	r := Look(context.Background(), dns, hosts)
	for i, want := range []string{"behind Cloudflare", "on Hetzner Online", "behind CloudFront", "on a private network", "whose its address is could not be found", "on Hetzner Online", "the name leads nowhere now"} {
		if got := r[hosts[i]].Says(); got != want {
			t.Errorf("%s: got %q, want %q", hosts[i], got, want)
		}
	}
	if ips := r["shop.example"].IPs; ips[0] != "104.16.0.1" {
		t.Errorf("the short address goes first: %v", ips)
	}
}

func TestThrough(t *testing.T) {
	h := Look(context.Background(), dns, []string{"shop.example"})["shop.example"]
	h = h.Through(map[string]bool{"Cf-Ray": true, "X-Amz-Cf-Id": true, "X-Amzn-Requestid": true})
	var names []string
	for _, p := range h.Parties {
		names = append(names, p.Name)
	}
	if !slices.Equal(names, []string{"Cloudflare", "CloudFront", "AWS, API Gateway or Lambda"}) {
		t.Errorf("%v", names)
	}
}

func TestPrepare(t *testing.T) {
	for server, want := range map[string]string{"db.example": "", "intranet.example": "", "shop.example": "answers from Cloudflare", "files.example": "answers from CloudFront", "lost.example": "Nothing was tried", "none.example": "leads nowhere"} {
		_, err := Prepare(context.Background(), dns, server)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v", server, err)
		}
	}
}

func opens(t *testing.T, greets string) (port int, sent chan int) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	sent = make(chan int, 10)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Write([]byte(greets))
			n, _ := c.Read(make([]byte, 10))
			sent <- n
			c.Close()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port, sent
}

func TestKnock(t *testing.T) {
	ssh, sent := opens(t, "SSH-2.0-OpenSSH_9.6\r\n")
	quiet, _ := opens(t, "hello")
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := l.Addr().(*net.TCPAddr).Port
	l.Close()
	r := Scan{Server: "mine", IP: "127.0.0.1"}.knock(context.Background(), []int{closed, ssh, quiet}, 300*time.Millisecond, func(Scan) {})
	if len(r.Open) != 2 || r.Tried != 3 || !r.Done || len(r.Notes) != 0 {
		t.Fatalf("%+v", r)
	}
	for _, o := range r.Open {
		if o.Port == ssh && (o.Is != "SSH" || o.Version != "OpenSSH_9.6") || o.Port == quiet && o.Is != "" {
			t.Errorf("%+v", o)
		}
	}
	if n := <-sent; n != 0 {
		t.Errorf("it sent %d bytes", n)
	}
}

func TestRefused(t *testing.T) {
	open, _ := opens(t, "hello")
	var gone []int
	for range 3 {
		l, _ := net.Listen("tcp", "127.0.0.1:0")
		gone = append(gone, l.Addr().(*net.TCPAddr).Port)
		l.Close()
	}
	s := &Scan{IP: "127.0.0.1", Open: []Open{{Port: open}}}
	if s.refused(t.Context(), 300*time.Millisecond) {
		t.Error("it is still there")
	}
	for _, p := range gone {
		s.Open = append(s.Open, Open{Port: p})
	}
	if !s.refused(t.Context(), 300*time.Millisecond) {
		t.Error("most of what was open does not answer any more")
	}
}

func TestStopped(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if r := (Scan{IP: "127.0.0.1"}).knock(ctx, order(), time.Second, func(Scan) {}); !r.Done || len(r.Notes) != 1 {
		t.Errorf("%+v", r.Notes)
	}
	if o := order(); len(o) != lastPort || o[0] != 21 {
		t.Error("every port has to be there, and the usual ones first")
	}
}

func TestGreeting(t *testing.T) {
	for says, want := range map[string]string{
		"J\x00\x00\x00\x0a8.0.36\x00abc": "MySQL 8.0.36", "\x0a\x00\x00\x00\x0a5.5.5-10.11.6-MariaDB\x00": "MariaDB 5.5.5-10.11.6-MariaDB", "E\x00\x00\x00\xffj\x04Host is not allowed": "MySQL ",
		"SSH-2.0-dropbear\r\n": "SSH dropbear", "220 mail ESMTP ready": "SMTP ", "RFB 003.008\n": "VNC ", "\xff\xfd\x18\xff\xfd\x20": "Telnet ", "": " ", "hello": " ",
	} {
		if is, v := greeting([]byte(says)); is+" "+v != want {
			t.Errorf("%q: got %q", says, is+" "+v)
		}
	}
}
