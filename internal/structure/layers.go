package structure

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

type layer struct {
	id, name string
	folder   *regexp.Regexp
	ending   *regexp.Regexp
}

var layers = []layer{
	{"port", "Ports", is(`ports?`), ends(`Port`)},
	{"domain", "Domain", is(`domain`), nil},
	{"entry", "Controllers", is(`controllers?|rest|inbound|handlers?|routes?|routers?|endpoints?`), ends(`Controller|Resource|Router|Endpoint`)},
	{"view", "Views", is(`views?|templates?|pages?|components?|screens?`), regexp.MustCompile(`\.(blade\.php|vue|svelte|html)$`)},
	{"store", "Storage", is(`repositor(y|ies)|persistence|dao|outbound|infrastructure`), ends(`Repository|Dao|DAO`)},
	{"adapter", "Adapters", is(`adapters?`), ends(`Adapter`)},
	{"usecase", "Use cases", is(`use_?cases?|application|interactors?`), ends(`UseCase|Interactor|CommandHandler|QueryHandler`)},
	{"service", "Services", is(`services?`), ends(`Service`)},
	{"model", "Models", is(`models?|entit(y|ies)`), ends(`Model|Entity`)},
}

type style struct {
	name    string
	needs   []string
	against map[string][]string
}

var (
	inner  = map[string][]string{"domain": {"entry", "store", "adapter", "usecase", "service"}, "port": {"entry", "store", "adapter"}, "usecase": {"entry", "store", "adapter"}, "service": {"entry", "store", "adapter"}}
	styles = []style{
		{"Hexagonal architecture (ports and adapters)", []string{"port", "adapters"}, inner},
		{"Clean architecture (domain, application, infrastructure)", []string{"domain", "usecase", "store"}, inner},
		{"Layers (controllers, services, storage)", []string{"entry", "service", "store"}, map[string][]string{"store": {"service", "entry"}, "service": {"entry"}, "model": {"entry", "service"}}},
		{"MVC (models, views, controllers)", []string{"entry", "model", "view"}, map[string][]string{"model": {"entry", "view"}}},
		{"Controllers and models, without views", []string{"entry", "model"}, map[string][]string{"model": {"entry"}}},
	}
)

func is(names string) *regexp.Regexp   { return regexp.MustCompile(`(?i)^(` + names + `)$`) }
func ends(names string) *regexp.Regexp { return regexp.MustCompile(`\w(` + names + `)\.\w+$`) }

func layerOf(file string, core bool) string {
	folders := strings.Split(path.Dir(file), "/")
	name := strings.TrimSuffix(path.Base(file), path.Ext(file))
	if path.Ext(file) == ".py" {
		if name == "views" {
			return "entry"
		}
		folders = append(folders, name)
	}
	for _, l := range layers {
		if slices.ContainsFunc(folders, l.folder.MatchString) || l.id == "domain" && core && slices.Contains(folders, "core") && !slices.Contains(folders, "application") {
			return l.id
		}
	}
	for _, l := range layers {
		if l.ending != nil && l.ending.MatchString(path.Base(file)) {
			return l.id
		}
	}
	return ""
}
