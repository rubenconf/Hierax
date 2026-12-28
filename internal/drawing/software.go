package drawing

import (
	"path"

	"hierax/internal/containers"
)

type Folder struct {
	ID, Name, File string
	Packages       int
}

func OfSoftware(name string, s *containers.System, folders []Folder) *Drawing {
	d := &Drawing{Title: name, Journeys: []Journey{}, Missing: []Fact{}, Note: "What the files say, not what is running now."}
	column := 0
	if s != nil {
		d = OfContainers(name, s)
		for _, n := range d.Nodes {
			column = max(column, n.Place.Column+1)
		}
	}
	for i, f := range folders {
		d.Nodes = append(d.Nodes, Node{ID: f.ID, Kind: "backend", Name: f.Name, Parts: []string{path.Base(f.File), plural(f.Packages, "package")}, Weight: 1, Evidence: []Fact{{Text: f.File, Site: f.File + ":1"}}, Place: &Place{column, float64(i) * rowGap}})
	}
	d.noNulls()
	return d
}
