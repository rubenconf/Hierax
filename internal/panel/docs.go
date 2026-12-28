package panel

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"slices"
	"strings"
	"time"

	"hierax/internal/docs"
	"hierax/internal/drawing"
)

const docsWait = 90 * time.Second

type asked struct {
	Name  string
	There bool
}

func (p *Panel) LookAtDocs(ctx context.Context, o asked) (string, error) {
	p.mu.Lock()
	turn, all := p.turn, p.connections()
	p.mu.Unlock()
	i := named(all, func(name string) bool { return strings.EqualFold(name, o.Name) })
	if i < 0 && o.Name != "" {
		i = named(all, func(name string) bool { return strings.Contains(strings.ToLower(name), strings.ToLower(o.Name)) })
	}
	if i < 0 {
		return "", fmt.Errorf("the project does not ask anything to %s", o.Name)
	}
	c := all[i]
	ctx, stop := context.WithTimeout(ctx, docsWait)
	defer stop()
	sheet, err := p.sheetOf(ctx, c, o.There)
	looked := docs.Use{}
	if err != nil {
		looked.Error = err.Error()
	} else {
		looked.Sheet = *sheet
	}
	p.change(turn, func(e *status) {
		p.sheets = maps.Clone(p.sheets)
		if p.sheets == nil {
			p.sheets = map[string]docs.Use{}
		}
		p.sheets[c.Name] = looked
		e.Documented++
		e.Reading++
	})
	if err != nil {
		return "", err
	}
	c.Docs = sheet.Compare(c.Asks)
	return drawing.DocsText(c), nil
}

func named(all []drawing.Connection, is func(name string) bool) int {
	return slices.IndexFunc(all, func(c drawing.Connection) bool {
		return is(c.Name) && (c.Kind == "api" || c.Kind == "mcp" || c.Runs != "")
	})
}

func (p *Panel) sheetOf(ctx context.Context, c drawing.Connection, there bool) (*docs.Sheet, error) {
	switch {
	case c.Kind == "mcp" || c.Kind == "assistant":
		return p.library.OfServer(ctx, c.Runs)
	case c.Host == "" || net.ParseIP(c.Host) != nil:
		return nil, errors.New("its address is not written in the code")
	case there:
		return p.library.Ask(ctx, c.Host)
	}
	return p.library.OfAPI(ctx, c.Host)
}

func (p *Panel) connections() []drawing.Connection {
	if p.last == nil {
		return nil
	}
	all := p.last.Connections(p.withInterpreted(), p.status.Others)
	for i := range all {
		if looked, is := p.sheets[all[i].Name]; is {
			if all[i].Docs = looked.Compare(all[i].Asks); looked.Error != "" {
				all[i].Docs = &looked
			}
		}
	}
	return all
}
