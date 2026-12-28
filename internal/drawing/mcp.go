package drawing

import (
	"fmt"
	"slices"
	"strings"

	"hierax/internal/mcp"
	"hierax/internal/scripts"
)

func (h *Facts) MCP() []mcp.Server { return append([]mcp.Server{}, h.mcp...) }

func (h *Facts) isTool(q Request) bool { return q.Method == scripts.Tool }

func (h *Facts) HasMCP() bool { return len(h.mcp) > 0 || slices.ContainsFunc(h.requests(), h.isTool) }

func (h *Facts) isMCP(host string) bool {
	return host != "" && slices.ContainsFunc(h.mcp, func(s mcp.Server) bool { return !s.Assistant && s.Host == host })
}

func (b *system) mcpServers() (r []plug) {
	for _, s := range b.facts.mcp {
		if s.Assistant || len(r) == servicesShown {
			continue
		}
		p := plug{node: Node{ID: "mcp-" + s.Name, Kind: "external", Name: limit(s.Name, 28), Parts: serverParts(s), Evidence: []Fact{{Text: s.Where(), Site: s.Site}}}}
		if slices.ContainsFunc(r, func(o plug) bool { return o.node.ID == p.node.ID }) {
			continue
		}
		p.wires = b.wires(Flow{To: p.node.ID, Carries: "uses its tools", Seen: true, Evidence: []string{"MCP"}}, scripts.ServerPrefix+s.Name, []string{s.Site})
		r = append(r, p)
	}
	return r
}

func serverParts(s mcp.Server) []string {
	parts := []string{"runs here"}
	if s.Host != "" {
		parts[0] = "on another server"
	} else if s.Runs == "" {
		parts[0] = "decided at run time"
	}
	if s.Loose {
		parts = append(parts, "version not fixed")
	}
	if len(s.Keys) > 0 {
		parts = append(parts, "gets "+firstOf(s.Keys, 2))
	}
	return parts
}

func withServers(q Request) string {
	var names []string
	for _, o := range q.Outside {
		if name, is := strings.CutPrefix(o, scripts.ServerPrefix); is {
			names = append(names, name)
		}
	}
	if names == nil {
		return ""
	}
	return ", which uses the MCP server " + firstOf(names, 3)
}

func (h *Facts) MCPText() string {
	b := strings.Builder{}
	b.WriteString("MCP, according to the code and to its settings. No server was started or asked: the tools of the ones it uses are not known\n")
	for _, group := range []struct {
		title     string
		assistant bool
	}{{"The application uses", false}, {"The assistant of whoever develops uses, not the application", true}} {
		title := group.title + ":\n"
		for _, s := range h.mcp {
			if s.Assistant == group.assistant {
				b.WriteString(title + "- " + serverText(s) + "\n")
				for _, c := range ofServer(s).Asks {
					fmt.Fprintf(&b, "  - calls %s%s\n", askText(c), at(c.Site))
				}
				title = ""
			}
		}
	}
	title := "The application offers these tools:\n"
	for _, q := range h.requests() {
		if !h.isTool(q) {
			continue
		}
		fmt.Fprintf(&b, "%s- %s", title, strings.TrimPrefix(q.Path, "mcp/"))
		title = ""
		for _, does := range []struct {
			what string
			list []string
		}{{"writes", q.Writes}, {"reads", q.Reads}, {"uses", q.Outside}} {
			if len(does.list) > 0 {
				fmt.Fprintf(&b, ", %s %s", does.what, firstOf(does.list, 6))
			}
		}
		access := "no access control found"
		if len(q.Access) > 0 {
			access = strings.Join(q.Access, ", ")
		}
		fmt.Fprintf(&b, " [%s]%s\n", access, at(q.Site))
	}
	return b.String()
}

func serverText(s mcp.Server) string {
	text := s.Name + ": " + s.Where()
	if s.Loose {
		text += "; its version is not fixed, so what runs can change by itself"
	}
	if len(s.Keys) > 0 {
		text += "; it is given " + strings.Join(s.Keys, ", ")
	}
	if len(s.Opens) > 0 {
		text += "; it can open " + strings.Join(s.Opens, ", ")
	}
	if len(s.Written) > 0 {
		text += "; the value of " + strings.Join(s.Written, ", ") + " is written in the file"
	}
	return text + at(s.Site)
}
