package code

import (
	"encoding/json"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

type Package struct {
	Ecosystem   string `json:"ecosystem"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Range       string `json:"range"`
	Direct      bool   `json:"direct"`
	Development bool   `json:"development"`
	Site        string `json:"site"`
}

func line(s, lookup string) string {
	i := strings.Index(s, lookup)
	if i < 0 {
		return "1"
	}
	return strconv.Itoa(1 + strings.Count(s[:i], "\n"))
}

func (r *Result) locks(root fs.FS, folder string, da func(string) string) {
	directly := func(file string, keys ...string) map[string]string {
		m, s := map[string]json.RawMessage{}, map[string]string{}
		if json.Unmarshal([]byte(da(file)), &m) != nil {
			return s
		}
		for _, c := range keys {
			x := map[string]string{}
			json.Unmarshal(m[c], &x)
			for k, v := range x {
				s[k] = v
			}
		}
		return s
	}
	send := directly("composer.json", "require", "require-dev")
	r.PHP = send["php"]
	if t := da("composer.lock"); t != "" {
		var l struct {
			Packages []struct{ Name, Version string }
			Dev      []struct{ Name, Version string } `json:"packages-dev"`
		}
		if json.Unmarshal([]byte(t), &l) != nil {
			r.Notices = append(r.Notices, "composer.lock could not be read.")
		}
		for i, x := range append(slices.Clone(l.Packages), l.Dev...) {
			_, d := send[x.Name]
			r.Packages = append(r.Packages, Package{Ecosystem: "Packagist", Name: x.Name, Version: strings.TrimPrefix(x.Version, "v"), Direct: d, Development: i >= len(l.Packages), Site: "composer.lock:" + line(t, `"name": "`+x.Name+`"`)})
			if x.Name == "laravel/framework" {
				r.LaravelVersion = strings.TrimPrefix(x.Version, "v")
			}
		}
	} else if len(send) > 0 {
		r.Notices = append(r.Notices, "composer.lock is missing: the exact PHP versions the application uses are not known.")
	}
	npm := directly("package.json", "dependencies", "devDependencies")
	if t := da("package-lock.json"); t != "" {
		var l struct {
			Packages map[string]struct {
				Version   string
				Dev, Link bool
			}
		}
		json.Unmarshal([]byte(t), &l)
		if len(l.Packages) == 0 {
			r.Notices = append(r.Notices, "package-lock.json is not in a known format (version 2 or 3).")
		}
		for _, k := range sorted(l.Packages) {
			x := l.Packages[k]
			i := strings.LastIndex(k, "node_modules/")
			if i < 0 || x.Link || x.Version == "" {
				continue
			}
			n := k[i+13:]
			_, d := npm[n]
			r.Packages = append(r.Packages, Package{Ecosystem: "npm", Name: n, Version: x.Version, Direct: d && i == 0, Development: x.Dev, Site: "package-lock.json:" + line(t, `"`+k+`": {`)})
		}
	} else if len(npm) > 0 && da("yarn.lock") == "" && da("pnpm-lock.yaml") == "" {
		r.Notices = append(r.Notices, "package-lock.json is missing: the exact JavaScript versions the application uses are not known.")
	}
	r.versions(root, folder, da)
}
