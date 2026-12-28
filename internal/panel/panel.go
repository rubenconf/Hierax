package panel

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"hierax/internal/advisories"
	"hierax/internal/code"
	"hierax/internal/containers"
	"hierax/internal/docs"
	"hierax/internal/drawing"
	"hierax/internal/forms"
	"hierax/internal/hosting"
	"hierax/internal/llm"
	"hierax/internal/network"
	"hierax/internal/pick"
	"hierax/internal/repo"
	"hierax/internal/report"
	"hierax/internal/saved"
	"hierax/internal/schema"
	"hierax/internal/web"
	"hierax/internal/webserver"
)

//go:embed page
var files embed.FS

func Listen(port int) (l net.Listener, changed bool, err error) {
	l, err = net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil && port != 0 {
		l, err = net.Listen("tcp4", "127.0.0.1:0")
		changed = true
	}
	return l, changed, err
}

type model struct {
	Name    string `json:"name"`
	Company string `json:"company"`
}

type status struct {
	Version      int                     `json:"version"`
	Phase        string                  `json:"phase"`
	Progress     string                  `json:"progress"`
	Destination  string                  `json:"destination"`
	Error        string                  `json:"error"`
	Report       *report.Report          `json:"report"`
	Drawing      *drawing.Drawing        `json:"drawing"`
	Painted      *drawing.Drawing        `json:"painted,omitempty"`
	Models       []model                 `json:"models"`
	Model        string                  `json:"model"`
	Chat         bool                    `json:"chat"`
	IsDrawing    bool                    `json:"isDrawing"`
	DrawingError string                  `json:"drawingError"`
	Changes      []drawing.Change        `json:"changes,omitempty"`
	Effects      []drawing.Effect        `json:"effects,omitempty"`
	Since        string                  `json:"since"`
	Packages     []code.Package          `json:"packages,omitempty"`
	Checked      *checked                `json:"checked,omitempty"`
	System       bool                    `json:"system"`
	Whole        bool                    `json:"whole"`
	Structure    bool                    `json:"structure"`
	Data         bool                    `json:"data"`
	Overview     string                  `json:"overview"`
	Show         *shown                  `json:"show,omitempty"`
	Reading      int                     `json:"reading"`
	Unread       *unread                 `json:"unread,omitempty"`
	Hosts        map[string]hosting.Host `json:"hosts,omitempty"`
	Scans        []hosting.Scan          `json:"scans,omitempty"`
	Entrances    []web.Entrance          `json:"entrances,omitempty"`
	Others       []web.Other             `json:"others,omitempty"`
	Documented   int                     `json:"documented,omitempty"`
	Addresses    bool                    `json:"addresses,omitempty"`
	Domains      []hosting.Domain        `json:"domains,omitempty"`
}

func (e *status) organized(h *drawing.Facts) {
	s := h.Structure()
	e.Structure = s != nil && (s.Style != "" || len(s.Links) > 0)
}

func overview(h *drawing.Facts) string {
	if h.HasAPI() {
		return "api"
	}
	if d, _ := h.Overview(); d != nil {
		return "folders"
	}
	return ""
}

type Panel struct {
	accessKey  string
	host       string
	folder     string
	advisories string
	registers  []string
	names      hosting.Names
	runDocker  containers.Docker
	library    *docs.Library
	models     func() []llm.Model
	pick       func(start string) (string, error)
	byChat     bool
	outside    bool
	stealth    bool
	chat       chatLine

	mu      sync.Mutex
	turn    int
	withKey []llm.Model
	openProject
}

type openProject struct {
	ctx        context.Context
	stop       context.CancelFunc
	status     status
	facts      *drawing.Facts
	base, last *drawing.Facts
	reach      *network.Reach
	server     *webserver.Set
	source     *code.Result
	reviewed   map[string]bool
	told       bool
	restored   bool
	changed    []string
	kept       saved.Kept
	forms      []forms.Form
	containers *containers.System
	docker     *containers.System
	live       *containers.Live
	sheets     map[string]docs.Use
	dockerFile string
	data       []schema.Table
	painted    [2]string
	trip       []string
	asked      [][2]string
}

func emptyProject(version int) openProject {
	ctx, stop := context.WithCancel(context.Background())
	return openProject{ctx: ctx, stop: stop, status: status{Phase: "empty", Version: version}}
}

func New(l net.Listener, folder string) *Panel {
	b := make([]byte, 24)
	rand.Read(b)
	return &Panel{
		accessKey: hex.EncodeToString(b), host: l.Addr().String(), folder: folder,
		advisories: advisories.Service, registers: hosting.Registers,
		names: net.DefaultResolver, runDocker: containers.RunDocker, library: docs.Public(), models: llm.Available, pick: pick.Folder, chat: chatLine{news: make(chan string, questionsWaiting)}, openProject: emptyProject(0),
	}
}

func (p *Panel) AskOutside() { p.outside = true }

func (p *Panel) GoLightly() { p.stealth = true }

func (p *Panel) Address() string { return "http://" + p.host + "/#" + p.accessKey }

func (p *Panel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if r.Host != p.host {
		http.Error(w, "not allowed", http.StatusForbidden)
		return
	}
	if r.Method == "GET" && (r.URL.Path == "/" || strings.Contains(r.URL.Path, ".")) {
		page, _ := fs.Sub(files, "page")
		http.FileServerFS(page).ServeHTTP(w, r)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Hierax")), []byte(p.accessKey)) != 1 {
		http.Error(w, "not allowed", http.StatusForbidden)
		return
	}
	answers, ok := routes[r.Method+" "+r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	v, err := answers(p, r)
	reply(w, v, err)
}

func (p *Panel) Erase() {
	p.mu.Lock()
	p.turn++
	p.stop()
	p.openProject = emptyProject(p.status.Version + 1)
	p.mu.Unlock()
	debug.FreeOSMemory()
}

func (p *Panel) change(turn int, f func(*status)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.turn == turn {
		f(&p.status)
		p.status.Version++
	}
}

func (p *Panel) Highlight(from, to string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.facts == nil || p.status.Drawing == nil {
		return "", errNoMap
	}
	base, d, err := p.facts.Paint(p.status.Drawing, from, to)
	if err != nil {
		return "", err
	}
	p.status.Drawing, p.status.Painted, p.painted, p.trip, p.status.Show = base, d, [2]string{from, to}, nil, nil
	p.facts.Locate(base, p.status.Changes)
	p.status.Version++
	if a := [2]string{from, to}; !slices.Contains(p.asked, a) {
		p.asked = append(p.asked, a)
	}
	p.save()
	return d.Path.AsText(d), nil
}

func (p *Panel) Place(places map[string]drawing.Place) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.status.Phase != "ready" {
		return
	}
	maps.Copy(places, p.status.Drawing.Places())
	p.status.Drawing.Put(places)
	if p.status.Painted != nil {
		p.status.Painted.Put(places)
	}
	p.save()
}

func (p *Panel) save() {
	if d := p.status.Drawing; d != nil && d.Author == "" && !isWeb(p.status.Destination) {
		if err := saved.Save(p.folder, p.status.Destination, d, p.asked, p.kept); err != nil {
			p.status.Report.Notices = append(p.status.Report.Notices, "The map could not be saved: "+err.Error())
			p.folder = ""
		}
	}
}

func (p *Panel) Draw(name string, withCode bool) bool {
	var chosen llm.Model
	for _, m := range p.allModels() {
		if m.Name() == name {
			chosen = m
		}
	}
	p.mu.Lock()
	h, turn := p.facts, p.turn
	if chosen == nil || h == nil || p.status.IsDrawing {
		p.mu.Unlock()
		return false
	}
	ctx, stop := context.WithTimeout(p.ctx, 5*time.Minute)
	p.status.IsDrawing, p.status.DrawingError = true, ""
	p.status.Version++
	p.mu.Unlock()
	go func() {
		defer stop()
		d, err := drawing.Draw(ctx, chosen, h, withCode, func(d *drawing.Drawing) {
			p.change(turn, func(e *status) { d.Put(e.Drawing.Places()); e.Drawing = d })
		})
		p.change(turn, func(e *status) {
			e.IsDrawing = false
			if err != nil {
				e.DrawingError = err.Error()
				return
			}
			d.Put(e.Drawing.Places())
			e.Drawing = d
		})
	}()
	return true
}

func (p *Panel) allModels() []llm.Model {
	r := p.models()
	p.mu.Lock()
	defer p.mu.Unlock()
	return append(r, p.withKey...)
}

func names(ms []llm.Model) []model {
	r := []model{}
	for _, m := range ms {
		r = append(r, model{m.Name(), m.Company()})
	}
	return r
}

func isWeb(d string) bool {
	return !isRepo(d) && (strings.HasPrefix(d, "http://") || strings.HasPrefix(d, "https://") || strings.HasPrefix(d, "localhost"))
}

func isRepo(d string) bool {
	_, ok := repo.Of(d)
	return ok
}

var isDomain = regexp.MustCompile(`^[\w-]+(\.[\w-]+)*\.[a-z]{2,}(:\d+)?(/.*)?$`)

func Where(s string) (string, error) {
	if isWeb(s) || isRepo(s) {
		return s, nil
	}
	if info, err := os.Stat(s); err == nil && info.IsDir() {
		return filepath.Abs(s)
	} else if err == nil {
		return "", fmt.Errorf("%q is a file: give the folder of the project", s)
	}
	if isDomain.MatchString(s) {
		return "https://" + s, nil
	}
	return "", fmt.Errorf("%q is not a folder nor an address", s)
}
