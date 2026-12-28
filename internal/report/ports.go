package report

import (
	"fmt"
	"slices"
	"strings"

	"hierax/internal/hosting"
)

const aPort = "port "

var (
	keepsData = []string{"MySQL", "MariaDB", "PostgreSQL", "SQL Server", "Oracle", "MongoDB", "Redis", "Elasticsearch", "Memcached", "CouchDB"}
	commands  = []string{"SSH", "Remote Desktop", "VNC", "Telnet", "Docker", "SMB"}
)

func (r *Report) WithPorts(scans []hosting.Scan) *Report {
	if r == nil {
		return nil
	}
	c := *r
	c.Problems = slices.DeleteFunc(slices.Clone(r.Problems), func(p Problem) bool { return strings.HasPrefix(p.Site, aPort) })
	for _, s := range scans {
		if s.Private || !s.Done {
			continue
		}
		for _, o := range s.Open {
			if p, ok := ofPort(s, o); ok {
				c.Problems = append(c.Problems, p)
			}
		}
	}
	return &c
}

func ofPort(s hosting.Scan, o hosting.Open) (p Problem, ok bool) {
	name, guess := o.Service()
	p = Problem{Title: fmt.Sprintf("%s can be reached on port %d of %s", name, o.Port, s.Server), Severity: "high", Site: fmt.Sprintf("%s%d of %s", aPort, o.Port, s.Server)}
	seen := "It accepted a connection from this computer. "
	if guess {
		p.Title, p.Severity = fmt.Sprintf("Port %d of %s is open, the usual one of %s", o.Port, s.Server, name), "medium"
		seen += "What it is comes only from its number. "
	}
	switch {
	case o.NoPassword:
		p.Title = fmt.Sprintf("%s on port %d of %s asks for no password", name, o.Port, s.Server)
		p.Reason = seen + "It obeyed an order without knowing who was asking: whoever gets to it can usually read and change all it keeps."
		p.Fix = "set a password, and let only the application reach it."
	case slices.Contains(keepsData, name):
		p.Reason = seen + "If it does the same from any network, only its password is in between, and changing the number of the port does not hide it."
		p.Fix = "let only the application reach it, with the firewall or by listening on the private network."
	case name == "SSH":
		p.Severity = "low"
		p.Reason = seen + "It is a way to enter the server that anyone can try if it does the same from any network."
		p.Fix = "allow it only from known addresses or a VPN, and only with keys."
	case slices.Contains(commands, name):
		p.Reason = seen + "Whoever enters by it controls the machine or its files."
		p.Fix = "close it to the internet, and use a VPN."
	default:
		return p, false
	}
	return p, true
}
