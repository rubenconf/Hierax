package docs

import (
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/yaml"
)

const (
	fieldsTold = 14
	deepest    = 6
)

type Endpoint struct {
	Method string   `json:"method"`
	Path   string   `json:"path"`
	Old    bool     `json:"old"`
	Takes  []string `json:"takes"`
	Gives  []string `json:"gives"`
}

type Sheet struct {
	From      string     `json:"from"`
	Version   string     `json:"version"`
	Copied    string     `json:"copied"`
	Endpoints []Endpoint `json:"endpoints"`
	base      string
}

var (
	methods   = []string{"get", "post", "put", "patch", "delete", "head"}
	isSuccess = regexp.MustCompile(`^(2\d\d|2XX|default)$`)
	isJSON    = regexp.MustCompile(`json|\*/\*`)
)

type book struct{ root *yaml.Entry }

func Read(text string) *Sheet {
	b := book{treeOf(text)}
	if b.root.At("openapi").Value+b.root.At("swagger").Value == "" {
		return nil
	}
	s := &Sheet{Version: b.root.At("info").At("version").Value, Endpoints: []Endpoint{}, base: b.base()}
	for _, p := range b.root.At("paths").Inside {
		for _, m := range methods {
			if o := p.At(m); len(o.Inside) > 0 && strings.HasPrefix(p.Key, "/") {
				s.Endpoints = append(s.Endpoints, Endpoint{strings.ToUpper(m), p.Key, o.At("deprecated").Value == "true", b.takes(p, o), b.gives(o)})
			}
		}
	}
	if len(s.Endpoints) == 0 {
		return nil
	}
	return s
}

func treeOf(text string) *yaml.Entry {
	var v any
	if strings.HasPrefix(strings.TrimSpace(text), "{") && json.Unmarshal([]byte(text), &v) == nil {
		return entryOf("", v)
	}
	return yaml.Read(text)
}

func entryOf(key string, v any) *yaml.Entry {
	e := &yaml.Entry{Key: key}
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			e.Inside = append(e.Inside, entryOf(k, x))
		}
		slices.SortFunc(e.Inside, func(a, b *yaml.Entry) int { return strings.Compare(a.Key, b.Key) })
	case []any:
		for _, x := range v {
			e.Inside = append(e.Inside, entryOf("", x))
		}
	case string:
		e.Value = v
	case bool:
		if v {
			e.Value = "true"
		}
	}
	return e
}

func (b book) base() string {
	if own := b.root.At("basePath").Value; own != "" {
		return strings.TrimSuffix(own, "/")
	}
	for _, s := range b.root.At("servers").Inside {
		if u, err := url.Parse(s.At("url").Value); err == nil {
			return strings.TrimSuffix(u.Path, "/")
		}
	}
	return ""
}

func (b book) follow(e *yaml.Entry) *yaml.Entry {
	for range deepest {
		ref, is := strings.CutPrefix(e.At("$ref").Value, "#/")
		if !is {
			return e
		}
		e = b.root
		for part := range strings.SplitSeq(ref, "/") {
			e = e.At(strings.NewReplacer("~1", "/", "~0", "~").Replace(part))
		}
	}
	return e
}

func (b book) takes(p, o *yaml.Entry) []string {
	var r []string
	for _, x := range slices.Concat(p.At("parameters").Inside, o.At("parameters").Inside) {
		if x = b.follow(x); x.At("in").Value == "body" {
			r = b.fields(x.At("schema"), r, deepest)
		} else if x.At("in").Value != "header" {
			r = with(r, x.At("name").Value)
		}
	}
	return told(b.content(b.follow(o.At("requestBody")), r))
}

func (b book) gives(o *yaml.Entry) []string {
	for _, x := range o.At("responses").Inside {
		if isSuccess.MatchString(x.Key) {
			x = b.follow(x)
			return told(b.fields(x.At("schema"), b.content(x, nil), deepest))
		}
	}
	return []string{}
}

func (b book) content(e *yaml.Entry, r []string) []string {
	kinds := e.At("content").Inside
	i := slices.IndexFunc(kinds, func(k *yaml.Entry) bool { return isJSON.MatchString(k.Key) })
	if len(kinds) == 0 {
		return r
	}
	return b.fields(kinds[max(i, 0)].At("schema"), r, deepest)
}

func (b book) fields(schema *yaml.Entry, r []string, deep int) []string {
	if schema = b.follow(schema); deep == 0 {
		return r
	}
	for _, x := range schema.At("properties").Inside {
		r = with(r, x.Key)
	}
	for _, x := range schema.At("allOf").Inside {
		r = b.fields(x, r, deep-1)
	}
	if len(r) == 0 && len(schema.At("items").Inside) > 0 {
		return b.fields(schema.At("items"), r, deep-1)
	}
	return r
}

func with(all []string, name string) []string {
	if name == "" || slices.Contains(all, name) {
		return all
	}
	return append(all, name)
}

func told(all []string) []string {
	if len(all) > fieldsTold {
		return append(slices.Clone(all[:fieldsTold]), "…")
	}
	return append([]string{}, all...)
}
