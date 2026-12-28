package drawing

import "slices"

const sendersShown = 3

func (b *system) wires(like Flow, outside string, sites []string) (r []Flow) {
	add := func(from, site string) {
		if len(r) == sendersShown || slices.ContainsFunc(r, func(f Flow) bool { return f.From == from }) {
			return
		}
		like.From, like.Sites, like.Code = from, []string{site}, []Chunk{}
		r = append(r, like)
	}
	for _, n := range b.Nodes {
		for _, q := range b.serves[n.ID] {
			if slices.Contains(q.Outside, outside) {
				add(n.ID, q.Site)
				break
			}
		}
	}
	fromRequests := len(r) > 0
	for _, site := range sites {
		if !fromRequests || b.isFront(fileOf(site)) {
			add(b.sender(site), site)
		}
	}
	return r
}

func (b *system) sender(site string) string {
	if from := b.layerOf(site); from != "" {
		return from
	}
	i, file := b.where(site), fileOf(site)
	layer, name, column := otherCode, "Code", atLayers
	if b.isFront(file) {
		layer, name, column = frontCode, "Frontend code", atScreens
	} else if len(b.rooms[i].columns[atDoor]) > 0 {
		return b.rooms[i].columns[atDoor][0]
	}
	b.putFiles(i, column, layer, name, append(slices.Clone(b.files[layerID(i, layer)]), file))
	return layerID(i, layer)
}
