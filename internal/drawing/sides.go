package drawing

import (
	"path"
	"slices"
	"strings"
)

const (
	sideFront = "Frontend"
	sideAPI   = "API"
	sideBack  = "Backend"
)

var (
	paints        = map[string]bool{".html": true, ".htm": true, ".css": true, ".scss": true, ".less": true, ".jsx": true, ".tsx": true, ".vue": true, ".svelte": true}
	serverScripts = map[string]bool{".js": true, ".mjs": true, ".ts": true}
)

func (h *Facts) frontFolder() string {
	folder := ""
	for i, p := range h.pages {
		in := path.Dir(p.File)
		for i > 0 && !within(folder, in) {
			folder = path.Dir(folder)
		}
		if i == 0 {
			folder = in
		}
	}
	if folder == "." || slices.ContainsFunc(h.requests(), func(q Request) bool { return within(folder, fileOf(q.Site)) }) {
		return ""
	}
	return folder
}

func within(folder, file string) bool {
	return folder == "." || file == folder || strings.HasPrefix(file, folder+"/")
}

func (b *system) isFront(file string) bool {
	return paints[path.Ext(file)] || b.front != "" && serverScripts[path.Ext(file)] && within(b.front, file)
}

func (r *room) grounds() (all []Zone) {
	if r.columns[atScreens] == nil && r.columns[atAddresses] == nil {
		return nil
	}
	for _, g := range []Zone{
		{Name: sideFront, Kind: "front", Nodes: r.columns[atScreens]},
		{Name: sideAPI, Kind: "api", Nodes: r.columns[atAddresses]},
		{Name: sideBack, Kind: "back", Nodes: slices.Concat(r.columns[atLayers:atTables]...)},
	} {
		if len(g.Nodes) > 0 {
			all = append(all, g)
		}
	}
	return all
}
