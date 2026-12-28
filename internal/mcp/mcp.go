package mcp

import (
	"cmp"
	"encoding/json"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"hierax/internal/secret"
)

type Server struct {
	Name      string   `json:"name"`
	Runs      string   `json:"runs"`
	Host      string   `json:"host"`
	Keys      []string `json:"keys"`
	Written   []string `json:"written"`
	Loose     bool     `json:"loose"`
	Assistant bool     `json:"assistant"`
	Site      string   `json:"site"`
	Opens     []string `json:"opens"`
	Calls     []Call   `json:"calls"`
}

type Call struct {
	Tool, Sends, Site string
}

var (
	configs = []string{".mcp.json", "mcp.json", ".cursor/mcp.json", ".vscode/mcp.json", ".gemini/settings.json", ".junie/mcp/mcp.json", ".roo/mcp.json", "claude_desktop_config.json"}

	downloads   = regexp.MustCompile(`^(npx|bunx|uvx|pipx|pnpm|yarn|npm|uv)$`)
	subcommand  = regexp.MustCompile(`^(dlx|exec|run|x|tool)$`)
	isProgram   = regexp.MustCompile(`(?i)\.(js|mjs|cjs|ts|py|php|jar|sh|exe|dll)$|/artisan$`)
	isPlace     = regexp.MustCompile(`^(\.{1,2}(/.*)?|~.*|/[^/].*|[A-Za-z]:[\\/].*|\$\{?\w+\}?.*)$`)
	fixed       = regexp.MustCompile(`.@v?\d|==\d`)
	isKey       = regexp.MustCompile(`(?i)key|token|secret|passw|credential|authorization`)
	placeholder = regexp.MustCompile(`^$|[$<{]|(?i)your[-_ ]|xxx|\.\.\.`)
	lineComment = regexp.MustCompile(`(?m)^\s*//.*$`)
)

func Configured(read func(name string) string) (servers []Server) {
	for _, file := range configs {
		text := read(file)
		var config struct {
			MCPServers, Servers map[string]struct {
				Command, URL, ServerURL string
				Args                    []string
				Env, Headers            map[string]string
			}
		}
		if json.Unmarshal([]byte(lineComment.ReplaceAllString(text, "")), &config) != nil {
			continue
		}
		names := config.MCPServers
		if names == nil {
			names = config.Servers
		}
		for name, c := range names {
			s := Server{Name: name, Assistant: true, Site: file + ":" + strconv.Itoa(lineOf(text, name))}
			s.Start(c.Command, c.Args)
			s.At(cmp.Or(c.URL, c.ServerURL))
			for _, given := range []map[string]string{c.Env, c.Headers} {
				for key, value := range given {
					s.Give(key, value)
				}
			}
			if s.Runs != "" || s.Host != "" {
				servers = append(servers, s)
			}
		}
	}
	return Distinct(servers)
}

func lineOf(text, name string) int {
	before, _, _ := strings.Cut(text, strconv.Quote(name))
	return 1 + strings.Count(before, "\n")
}

func (s *Server) Start(command string, args []string) {
	if words := strings.Fields(command); len(words) > 1 && len(args) == 0 {
		command, args = words[0], append(words[1:], args...)
	}
	if command == "" {
		return
	}
	s.Runs = path.Base(strings.ReplaceAll(command, `\`, "/"))
	isDownload := downloads.MatchString(s.Runs)
	for _, a := range args {
		if isPlace.MatchString(a) && !isProgram.MatchString(a) {
			s.Opens = append(s.Opens, secret.Mask(a))
		}
	}
	for _, a := range args {
		if strings.HasPrefix(a, "-") || isDownload && subcommand.MatchString(a) {
			continue
		}
		if strings.Contains(a, "://") || strings.Contains(a, "=") && !strings.Contains(a, "==") {
			break
		}
		s.Runs += " " + a
		s.Loose = isDownload && !fixed.MatchString(a)
		break
	}
}

func (s *Server) At(address string) {
	if u, err := url.Parse(address); err == nil {
		s.Host = u.Host
	}
}

func (s *Server) Give(key, value string) {
	if !slices.Contains(s.Keys, key) {
		s.Keys = append(s.Keys, key)
	}
	if isKey.MatchString(key) && !placeholder.MatchString(value) && !slices.Contains(s.Written, key) {
		s.Written = append(s.Written, key)
	}
}

func (s Server) Where() string { return cmp.Or(s.Host, s.Runs, "decided at run time") }

func Distinct(servers []Server) []Server {
	slices.SortFunc(servers, func(a, b Server) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Where(), b.Where()), cmp.Compare(a.Site, b.Site))
	})
	servers = slices.CompactFunc(servers, func(a, b Server) bool {
		return a.Name == b.Name && a.Where() == b.Where() && a.Assistant == b.Assistant
	})
	for i := range servers {
		servers[i].Keys = append([]string{}, servers[i].Keys...)
		servers[i].Written = append([]string{}, servers[i].Written...)
		slices.Sort(servers[i].Keys)
		slices.Sort(servers[i].Written)
	}
	return servers
}
