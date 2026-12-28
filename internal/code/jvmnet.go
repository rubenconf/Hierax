package code

import (
	"path"
	"regexp"
	"strings"
)

var (
	pomParent   = regexp.MustCompile(`(?s)<parent>(.*?)</parent>`)
	pomAsks     = regexp.MustCompile(`(?s)<dependency>(.*?)</dependency>`)
	pomComment  = regexp.MustCompile(`(?s)<!--.*?-->`)
	pomProperty = regexp.MustCompile(`<([\w.-]+)>([^<>\s]+)</[\w.-]+>`)
	reference   = regexp.MustCompile(`\$\{?([\w.-]+)\}?`)

	gradleAsks    = regexp.MustCompile(`(\w+)?[\s(]*["']([\w.-]+):([\w.-]+)(?::([^"':@]+))?["']`)
	gradlePlugin  = regexp.MustCompile(`id[\s(]*["']([\w.-]+)["']\)?\s+version\s+["']([^"']+)["']`)
	gradleValue   = regexp.MustCompile(`(?m)^\s*(?:ext\.|val |def |const val |set\()?["']?([\w.-]+)["']?\s*[=,]\s*["']?(\d[\w.-]*)["']?`)
	gradleCatalog = regexp.MustCompile(`(?m)^[\w-]+\s*=\s*\{\s*(?:module\s*=\s*"([\w.-]+):([\w.-]+)"|group\s*=\s*"([\w.-]+)",\s*name\s*=\s*"([\w.-]+)"),\s*version(?:\.ref)?\s*=\s*"([^"]+)"`)

	netAsks    = regexp.MustCompile(`(?s)<PackageReference\s+[^>]*?Include="([^"]+)"([^>]*?)(?:/>|>(.*?)</PackageReference>)`)
	netCentral = regexp.MustCompile(`<PackageVersion\s+[^>]*?Include="([^"]+)"[^>]*?Version="([^"]+)"`)
	netOld     = regexp.MustCompile(`<package\s+id="([^"]+)"\s+version="([^"]+)"`)
	netVersion = regexp.MustCompile(`Version(?:="|>)([^"<]+)`)
)

func tag(text, name string) string {
	_, after, _ := strings.Cut(text, "<"+name+">")
	value, _, _ := strings.Cut(after, "</"+name+">")
	return strings.TrimSpace(value)
}

func above(folder, name string, gives func(string) string) (r []string) {
	for ; ; folder = path.Dir(folder) {
		if t := gives(path.Join(folder, name)); t != "" {
			r = append(r, t)
		}
		if folder == "." {
			return r
		}
	}
}

func solve(version string, values map[string]string) string {
	for range 3 {
		version = reference.ReplaceAllStringFunc(version, func(v string) string { return values[strings.Trim(v, "${}")] })
	}
	return version
}

func (r *Result) maven(folder, text string, at func(string) string, gives func(string) string) {
	values, managed := map[string]string{}, map[string]string{}
	for _, t := range above(folder, "pom.xml", gives) {
		t = pomComment.ReplaceAllString(t, "")
		for _, m := range pomProperty.FindAllStringSubmatch(tag(t, "properties"), -1) {
			if values[m[1]] == "" {
				values[m[1]] = m[2]
			}
		}
		if p := pomParent.FindStringSubmatch(t); p != nil {
			managed[tag(p[1], "groupId")] = tag(p[1], "version")
		}
		for _, d := range pomAsks.FindAllStringSubmatch(tag(t, "dependencyManagement"), -1) {
			managed[tag(d[1], "groupId")+":"+tag(d[1], "artifactId")] = tag(d[1], "version")
		}
	}
	values["project.version"] = tag(pomParent.ReplaceAllString(text, ""), "version")
	for _, d := range pomAsks.FindAllStringSubmatch(pomComment.ReplaceAllString(text, ""), -1) {
		group, name := tag(d[1], "groupId"), tag(d[1], "artifactId")
		version := tag(d[1], "version")
		for _, k := range []string{group + ":" + name, group} {
			if version == "" {
				version = managed[k]
			}
		}
		if !strings.HasPrefix(group, "${") {
			r.put("Maven", group+":"+name, solve(version, values), tag(d[1], "scope") == "test", at("<artifactId>"+name+"<"))
		}
	}
}

func (r *Result) gradle(folder, text string, at func(string) string, gives func(string) string) {
	values, managed := map[string]string{}, map[string]string{}
	for _, name := range []string{"gradle.properties", "build.gradle", "build.gradle.kts", "libs.versions.toml"} {
		for _, t := range append(above(folder, name, gives), text) {
			for _, m := range gradleValue.FindAllStringSubmatch(t, -1) {
				if values[m[1]] == "" {
					values[m[1]] = m[2]
				}
			}
			for _, m := range gradlePlugin.FindAllStringSubmatch(t, -1) {
				managed[m[1]] = m[2]
			}
		}
	}
	for _, m := range gradleAsks.FindAllStringSubmatch(text, -1) {
		if m[1] == "module" || m[1] == "exclude" || !strings.Contains(m[2], ".") && m[4] == "" {
			continue
		}
		version := m[4]
		if version == "" {
			version = managed[m[2]]
		}
		r.put("Maven", m[2]+":"+m[3], solve(version, values), strings.HasPrefix(strings.ToLower(m[1]), "test"), at(m[2]+":"+m[3]))
	}
	for _, m := range gradleCatalog.FindAllStringSubmatch(text, -1) {
		version := m[5]
		if v := values[version]; v != "" {
			version = v
		}
		r.put("Maven", m[1]+m[3]+":"+m[2]+m[4], version, false, at(m[0]))
	}
}

func (r *Result) nuget(folder, name, text string, at func(string) string, gives func(string) string) {
	if strings.EqualFold(name, "packages.config") {
		for _, m := range netOld.FindAllStringSubmatch(text, -1) {
			r.put("NuGet", m[1], m[2], false, at(m[0]))
		}
		return
	}
	central := map[string]string{}
	for _, t := range above(folder, "Directory.Packages.props", gives) {
		for _, m := range netCentral.FindAllStringSubmatch(t, -1) {
			central[m[1]] = m[2]
		}
	}
	for _, m := range netAsks.FindAllStringSubmatch(text, -1) {
		version := central[m[1]]
		if v := netVersion.FindStringSubmatch(m[2] + m[3]); v != nil {
			version = v[1]
		}
		r.put("NuGet", m[1], version, false, at(`"`+m[1]+`"`))
	}
}
