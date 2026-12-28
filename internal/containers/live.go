package containers

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type Docker func(ctx context.Context, args ...string) ([]byte, error)

type Live struct {
	networks   []liveNetwork
	containers map[string]liveContainer
}

type liveNetwork struct {
	ID, Name string
	IPAM     struct {
		Config []struct{ Subnet, Gateway string }
	}
	Containers map[string]struct{ Name, IPv4Address string }
	Labels     map[string]string
}

type liveContainer struct{ service, project, folder string }

const containerLabels = `{{.Names}}|{{.Label "com.docker.compose.service"}}|{{.Label "com.docker.compose.project"}}|{{.Label "com.docker.compose.project.working_dir"}}`

var (
	errNoDocker   = errors.New("Docker does not answer on this computer: is it started?")
	errNotRunning = errors.New("no container of this project is running now")
	aDrive        = regexp.MustCompile(`^(?:/mnt|/run/desktop/mnt/host)?/([a-z])/`)
)

func RunDocker(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "docker", args...).Output()
}

func LookAtDocker(ctx context.Context, docker Docker) (*Live, error) {
	names, err := docker(ctx, "ps", "--no-trunc", "--format", containerLabels)
	if err != nil {
		return nil, errNoDocker
	}
	l := &Live{containers: map[string]liveContainer{}}
	for line := range strings.Lines(string(names)) {
		if p := strings.SplitN(strings.TrimSpace(line), "|", 4); len(p) == 4 {
			l.containers[p[0]] = liveContainer{p[1], p[2], p[3]}
		}
	}
	ids, err := docker(ctx, "network", "ls", "-q")
	if err != nil {
		return nil, errNoDocker
	}
	if len(strings.Fields(string(ids))) == 0 {
		return l, nil
	}
	b, err := docker(ctx, append([]string{"network", "inspect"}, strings.Fields(string(ids))...)...)
	if err != nil || json.Unmarshal(b, &l.networks) != nil {
		return nil, errNoDocker
	}
	return l, nil
}

func (s *System) Running(l *Live, folder string) (*System, error) {
	r, found := *s, false
	r.Networks, r.Containers = slices.Clone(s.Networks), slices.Clone(s.Containers)
	for _, n := range l.networks {
		for _, on := range n.Containers {
			i := r.running(l.containers[on.Name], on.Name, folder)
			if i < 0 {
				continue
			}
			found = true
			c := &r.Containers[i]
			address, _, _ := strings.Cut(on.IPv4Address, "/")
			if j := r.networkOf(n, *c); j >= 0 && address != "" {
				r.Networks[j].now(n)
				c.now(r.Networks[j].Name, address)
			}
		}
	}
	if !found {
		return nil, errNotRunning
	}
	return &r, nil
}

func (s *System) running(c liveContainer, name, folder string) int {
	return slices.IndexFunc(s.Containers, func(o Container) bool {
		if c.service == "" || !isInside(c.folder, folder) {
			return slices.Contains(o.names, name) && name != o.Name && (c.service == "" || c.service == o.Name)
		}
		return c.service == o.ID || strings.HasSuffix(o.ID, "/"+c.service) && isInside(c.folder, filepath.Join(folder, o.App))
	})
}

func (s *System) networkOf(n liveNetwork, c Container) int {
	key := n.Labels["com.docker.compose.network"]
	return slices.IndexFunc(s.Networks, func(o Network) bool {
		return slices.Contains(c.Networks, o.Name) && (o.Name == n.Name || key != "" && (o.Name == key || strings.HasSuffix(o.Name, "/"+key) || strings.HasSuffix(o.Name, "_"+key)))
	})
}

func isInside(place, folder string) bool {
	place, folder = samePlace(place), samePlace(folder)
	return place != "" && folder != "" && (place == folder || strings.HasPrefix(place, folder+"/"))
}

func samePlace(folder string) string {
	folder = strings.ToLower(strings.ReplaceAll(folder, `\`, "/"))
	return strings.TrimRight(aDrive.ReplaceAllString(folder, "$1:/"), "/")
}

func (n *Network) now(live liveNetwork) {
	n.Ranges, n.Gateway = []string{}, ""
	for _, c := range live.IPAM.Config {
		n.Ranges = append(n.Ranges, c.Subnet)
		n.Gateway = cmp.Or(n.Gateway, c.Gateway)
	}
}

func (c *Container) now(network, address string) {
	c.Fixed = append(slices.DeleteFunc(slices.Clone(c.Fixed), func(f Fixed) bool { return f.Network == network && !f.Now }), Fixed{Network: network, Address: address, Now: true})
	slices.SortFunc(c.Fixed, func(a, b Fixed) int {
		return cmp.Or(cmp.Compare(a.Network, b.Network), cmp.Compare(a.Address, b.Address))
	})
}

func (c Container) Addresses() (r []string) {
	for _, f := range c.Fixed {
		address := f.Address
		if f.Guess {
			address = About + address
		}
		if !slices.Contains(r, address) {
			r = append(r, address)
		}
	}
	return r
}
