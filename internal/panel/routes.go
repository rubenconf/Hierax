package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"hierax/internal/drawing"
	"hierax/internal/llm"
	"hierax/internal/saved"
)

const maxBody = 64 << 10

var (
	errNotUnderstood = errors.New("not understood")
	errNoMap         = errors.New("there is no map yet")
)

type answer func(*Panel, *http.Request) (any, error)

var routes = map[string]answer{
	"GET /state":   locked((*Panel).state),
	"GET /facts":   locked((*Panel).factsForModel),
	"GET /text":    locked((*Panel).text),
	"GET /changes": locked((*Panel).changes),
	"GET /unread":  locked(func(p *Panel, _ *http.Request) (any, error) { return p.status.Unread.text() + p.limits(), nil }),
	"GET /tree":    func(p *Panel, r *http.Request) (any, error) { return p.Tree(r.URL.Query().Get("place")) },
	"GET /ports":   func(p *Panel, _ *http.Request) (any, error) { return p.knocking(), nil },
	"GET /models":  func(p *Panel, _ *http.Request) (any, error) { return names(p.allModels()), nil },

	"POST /versions":  locked((*Panel).versionsView),
	"POST /access":    locked((*Panel).accessView),
	"POST /structure": locked((*Panel).structureView),
	"POST /system":    locked(given((*Panel).systemView)),
	"POST /tables":    locked(given((*Panel).tablesView)),
	"POST /overview":  locked(given((*Panel).overviewView)),
	"POST /inside":    locked(given((*Panel).insideView)),

	"POST /paint": given(func(p *Panel, _ context.Context, o struct{ From, To string }) (any, error) {
		return p.Highlight(o.From, o.To)
	}),
	"POST /trip": given(func(p *Panel, _ context.Context, o struct{ Places []string }) (any, error) {
		return p.Simulate(o.Places)
	}),
	"POST /show":  given(func(p *Panel, _ context.Context, o struct{ What []string }) (any, error) { return p.Show(o.What...) }),
	"POST /clear": locked((*Panel).clear),
	"POST /seen":  func(p *Panel, _ *http.Request) (any, error) { p.Seen(); return nil, nil },
	"POST /places": given(func(p *Panel, _ context.Context, places map[string]drawing.Place) (any, error) {
		p.Place(places)
		return nil, nil
	}),

	"POST /cves":       func(p *Panel, r *http.Request) (any, error) { return p.CheckSoftware(r.Context()) },
	"POST /addresses":  func(p *Panel, r *http.Request) (any, error) { return p.LookAtDocker(r.Context()) },
	"POST /behind":     func(p *Panel, r *http.Request) (any, error) { return p.LookBehind(r.Context()) },
	"POST /docs":       given(func(p *Panel, ctx context.Context, o asked) (any, error) { return p.LookAtDocs(ctx, o) }),
	"POST /subdomains": given(func(p *Panel, ctx context.Context, o server) (any, error) { return p.FindSubdomains(ctx, o.Server) }),
	"POST /ports":      given(func(p *Panel, ctx context.Context, o server) (any, error) { return nil, p.Knock(ctx, o.Server) }),

	"POST /model": given(func(p *Panel, _ context.Context, o struct{ Model string }) (any, error) { return nil, p.Use(o.Model) }),
	"POST /interpret": given(func(p *Panel, _ context.Context, o struct{ Model string }) (any, error) {
		return nil, p.Interpret(o.Model)
	}),
	"POST /pending": func(p *Panel, _ *http.Request) (any, error) { return p.Pending() },
	"POST /note": given(func(p *Panel, _ context.Context, o struct{ Kind, What, Site, Of string }) (any, error) {
		return "Noted on the map as interpreted.\n", p.Note(o.Kind, o.What, o.Site, o.Of)
	}),
	"POST /learn": given(func(p *Panel, _ context.Context, o struct {
		Kind, Site, Covers string
		Says               []string
	}) (any, error) {
		return p.Learn(o.Kind, o.Site, o.Says, o.Covers)
	}),
	"POST /unlearn": given(func(p *Panel, _ context.Context, o struct{ What string }) (any, error) { return p.Unlearn(o.What) }),
	"POST /review":  func(p *Panel, _ *http.Request) (any, error) { return p.Review() },
	"POST /code":    given(func(p *Panel, _ context.Context, o struct{ Site string }) (any, error) { return p.Code(o.Site) }),
	"POST /find":    given(func(p *Panel, _ context.Context, o struct{ Text string }) (any, error) { return p.Find(o.Text) }),
	"POST /wait":    func(p *Panel, r *http.Request) (any, error) { return p.Wait(r.Context()), nil },
	"POST /key":     given((*Panel).connectKey),
	"POST /draw":    given((*Panel).draw),

	"POST /folder":  func(p *Panel, _ *http.Request) (any, error) { return p.chooseFolder() },
	"POST /analyze": given((*Panel).open),
	"POST /erase":   (*Panel).forget,
}

type server struct{ Server string }

func given[T any](f func(*Panel, context.Context, T) (any, error)) answer {
	return func(p *Panel, r *http.Request) (any, error) {
		var o T
		if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&o); err != nil && err != io.EOF {
			return nil, errNotUnderstood
		}
		return f(p, r.Context(), o)
	}
}

func locked(f answer) answer {
	return func(p *Panel, r *http.Request) (any, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		v, err := f(p, r)
		if _, isText := v.(string); err != nil || v == nil || isText {
			return v, err
		}
		return json.Marshal(v)
	}
}

func reply(w http.ResponseWriter, v any, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	switch v := v.(type) {
	case nil:
		w.WriteHeader(http.StatusNoContent)
	case string:
		io.WriteString(w, v)
	case []byte:
		w.Header().Set("Content-Type", "application/json")
		w.Write(v)
	default:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
}

func (p *Panel) state(r *http.Request) (any, error) {
	if r.URL.Query().Get("version") == strconv.Itoa(p.status.Version) {
		return nil, nil
	}
	return p.status, nil
}

func (p *Panel) factsForModel(*http.Request) (any, error) {
	if p.facts == nil {
		return nil, errNoMap
	}
	return map[string]string{"names": p.facts.Text(), "code": p.facts.Code()}, nil
}

func (p *Panel) changes(*http.Request) (any, error) {
	if p.facts == nil {
		return nil, errNoMap
	}
	return drawing.ChangesText(p.status.Since, p.status.Effects, p.status.Changes), nil
}

func (p *Panel) text(*http.Request) (any, error) {
	if p.facts == nil {
		return nil, errNoMap
	}
	parts := []string{p.facts.With(p.found()).AsText(p.status.Drawing)}
	add := func(has bool, text func() string) {
		if has {
			parts = append(parts, text())
		}
	}
	hosting, server := drawing.HostingText(p.hosting()), p.server.Text()
	add(p.status.Report != nil, func() string { return p.status.Report.Text() })
	add(p.reach != nil, func() string { return drawing.ReachText(p.withInterpreted()) })
	add(hosting != "", func() string { return hosting })
	for _, d := range p.status.Domains {
		parts = append(parts, subdomainsText(&d))
	}
	add(p.last.HasMCP(), p.last.MCPText)
	add(p.containers != nil, func() string { return drawing.ContainersText(p.containers) })
	add(server != "", func() string { return server })
	add(p.last.Structure() != nil, p.last.StructureText)
	add(p.read().HasAccess(), p.read().AccessText)
	add(len(p.data) > 0, func() string { return drawing.TablesText(p.data) })
	text := strings.Join(parts, "\n") + p.status.Unread.text() + p.limits()
	if len(p.status.Packages) > 0 {
		text += "\n" + softwareText(p.status.Packages, p.status.Checked)
	}
	if len(p.status.Changes) > 0 {
		text += fmt.Sprintf("\nCHANGES since %s: %d in the code, %d in what the application does. The command \"changes\" lists them.\n", p.status.Since, len(p.status.Changes), len(p.status.Effects))
	}
	if len(p.asked) > 0 {
		text += "\nALREADY ASKED\n"
	}
	for _, a := range p.asked {
		text += "- " + strings.TrimSuffix(a[0]+" → "+a[1], " → ") + "\n"
	}
	return text, nil
}

func (p *Panel) systemView(_ context.Context, o struct{ File string }) (any, error) {
	if p.last == nil || !p.status.System {
		return nil, errors.New("neither requests nor containers were found")
	}
	files := []string{}
	if p.docker != nil {
		files = p.docker.Files()
	}
	if o.File != "" {
		if err := p.pickDocker(o.File); err != nil {
			return nil, err
		}
	}
	return map[string]any{
		"system": p.withAddresses(), "computer": p.computer(), "files": files, "drawing": p.system(),
		"connections": p.connections(),
		"requests":    p.read().Requests(), "tables": p.data, "software": p.software(),
	}, nil
}

func (p *Panel) accessView(r *http.Request) (any, error) {
	system, err := p.systemView(r.Context(), struct{ File string }{})
	if err != nil {
		return nil, err
	}
	view, read := system.(map[string]any), p.read()
	view["strangers"] = read.Strangers(view["drawing"].(*drawing.Drawing), p.containers, p.data, p.hosting())
	if read.HasAccess() {
		view["checks"] = read.Access()
	}
	return view, nil
}

func (p *Panel) structureView(*http.Request) (any, error) {
	if p.last == nil || p.last.Structure() == nil {
		return nil, errors.New("its structure was not read")
	}
	return map[string]any{"structure": p.last.Structure(), "drawing": p.last.OfStructure()}, nil
}

func (p *Panel) tablesView(_ context.Context, o struct{ Around string }) (any, error) {
	if len(p.data) == 0 || p.last == nil {
		return nil, errors.New("no table was found in the code")
	}
	return map[string]any{"tables": p.data, "uses": p.read().TableUses(), "drawing": drawing.OfTables(p.projectName(), p.data, o.Around)}, nil
}

func (p *Panel) overviewView(_ context.Context, o struct{ Area string }) (any, error) {
	if p.last == nil {
		return nil, errNoMap
	}
	if p.read().HasAPI() {
		d, areas := p.read().API(o.Area)
		return map[string]any{"drawing": d, "areas": areas}, nil
	}
	d, areas := p.read().Overview()
	return map[string]any{"drawing": d, "areas": areas}, nil
}

func (p *Panel) insideView(_ context.Context, o struct{ Places []string }) (any, error) {
	if p.last == nil {
		return nil, errNoMap
	}
	return p.last.Select(o.Places...)
}

func (p *Panel) clear(*http.Request) (any, error) {
	p.status.Painted, p.painted, p.trip, p.status.Show = nil, [2]string{}, nil, nil
	p.status.Version++
	return nil, nil
}

func (p *Panel) connectKey(ctx context.Context, o struct{ Service, AccessKey string }) (any, error) {
	ms, err := llm.ConnectKey(ctx, o.Service, o.AccessKey)
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.withKey = ms
	return names(ms), nil
}

func (p *Panel) draw(_ context.Context, o struct {
	Model string
	Code  bool
}) (any, error) {
	if !p.Draw(o.Model, o.Code) {
		return nil, errors.New("cannot draw")
	}
	return nil, nil
}

func (p *Panel) open(_ context.Context, o struct{ Destination string }) (any, error) {
	written := strings.Trim(strings.TrimSpace(o.Destination), `"`)
	destination, err := Where(written)
	if err != nil && isQuestion(written) {
		return p.askChat(written)
	}
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.chat.opening = destination
	p.mu.Unlock()
	p.Analyze(destination)
	return nil, nil
}

func (p *Panel) forget(*http.Request) (any, error) {
	p.mu.Lock()
	p.withKey = nil
	project := p.status.Destination
	p.mu.Unlock()
	p.Erase()
	if project == "" {
		return nil, nil
	}
	return nil, saved.Delete(p.folder, project)
}
