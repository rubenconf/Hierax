package tree

type Node struct {
	Kind, Field string
	Named       bool
	A, B        int
	Kids        []*Node
	Up          *Node
	At          int
}

type cursor interface {
	now() Node
	down() bool
	next() bool
	up() bool
}

func build(c cursor) *Node {
	top := c.now()
	at := &top
	for {
		if c.down() {
			at = at.with(c.now())
			continue
		}
		for !c.next() {
			if at = at.Up; at == nil || !c.up() {
				return &top
			}
		}
		at = at.Up.with(c.now())
	}
}

func (n *Node) with(kid Node) *Node {
	kid.Up, kid.At = n, len(n.Kids)
	n.Kids = append(n.Kids, &kid)
	return &kid
}

func (n *Node) Get(field string) *Node {
	for _, k := range n.Kids {
		if k.Field == field {
			return k
		}
	}
	return nil
}

func (n *Node) First(kinds ...string) *Node {
	for _, k := range n.Kids {
		for _, kind := range kinds {
			if k.Kind == kind {
				return k
			}
		}
	}
	return nil
}

func (n *Node) Each(do func(*Node) bool) {
	if !do(n) {
		return
	}
	for _, k := range n.Kids {
		k.Each(do)
	}
}
