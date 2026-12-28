package containers

import (
	"cmp"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/folders"
	"hierax/internal/yaml"
)

const deepestManifest = 7

var (
	isYAML     = regexp.MustCompile(`(?i)\.ya?ml$`)
	isManifest = regexp.MustCompile(`(?m)^\s*(- )?apiVersion:`)
	isTemplate = regexp.MustCompile(`\{\{-? *[.\w]`)
	ofDocument = regexp.MustCompile(`(?m)^---.*$`)
	runs       = regexp.MustCompile(`^(Deployment|StatefulSet|DaemonSet|ReplicaSet|Job|CronJob|Pod)$`)
)

const (
	docker     = "DOCKER"
	kubernetes = "KUBERNETES"
)

type manifest struct {
	*yaml.Entry
	file, kind, name string
}

type pod struct {
	manifest
	labels, spec *yaml.Entry
	services     []string
}

type cluster struct {
	*System
	all  []manifest
	pods []pod
}

func (s *System) Runner() string {
	if s != nil && slices.ContainsFunc(s.Networks, func(n Network) bool { return n.Cluster }) {
		return kubernetes
	}
	return docker
}

func IsYAML(name string) bool { return isYAML.MatchString(name) }

func readCluster(root fs.FS, dockers []string) *System {
	k := &cluster{System: newSystem("")}
	var templates []string
	for _, p := range yamlFiles(root) {
		text := read(root, p)
		switch {
		case !isManifest.MatchString(text):
		case isTemplate.MatchString(text):
			templates = append(templates, p)
		default:
			k.documents(p, text)
		}
	}
	for _, m := range k.all {
		if runs.MatchString(m.kind) {
			k.run(m)
		}
	}
	if len(k.pods) == 0 {
		return nil
	}
	for _, m := range k.all {
		switch m.kind {
		case "Service":
			k.service(m)
		case "ConfigMap", "Secret":
			k.values(m)
		}
	}
	for _, m := range k.all {
		if m.kind == "Ingress" {
			k.ingress(m)
		}
	}
	k.network(Network{Name: "cluster", Cluster: true, Ranges: []string{}, Site: site(k.pods[0].file, k.pods[0].At("kind").Line)})
	k.place(dockers)
	k.Others = append(k.Others, templates...)
	return k.System
}

func yamlFiles(root fs.FS) (r []string) {
	fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case d.IsDir() && p != "." && (folders.Skip(p) || noInterest.MatchString(d.Name()) || strings.Count(p, "/") >= deepestManifest):
			return fs.SkipDir
		case d.Type().IsRegular() && IsYAML(p) && !isCompose.MatchString(d.Name()):
			r = append(r, p)
		}
		return nil
	})
	slices.SortStableFunc(r, func(a, b string) int { return strings.Count(a, "/") - strings.Count(b, "/") })
	return r
}

func (k *cluster) documents(file, text string) {
	from := 0
	for _, at := range append(ofDocument.FindAllStringIndex(text, -1), []int{len(text), len(text)}) {
		doc := yaml.Read(strings.Repeat("\n", strings.Count(text[:from], "\n")) + text[from:at[0]])
		for _, e := range append([]*yaml.Entry{doc}, doc.At("items").Inside...) {
			m := manifest{e, file, e.At("kind").Value, e.At("metadata").At("name").Value}
			if m.name != "" && slices.ContainsFunc(k.all, m.repeats) {
				k.leave(file)
			} else if m.name != "" {
				k.all = append(k.all, m)
			}
		}
		from = at[1]
	}
}

func (m manifest) repeats(o manifest) bool {
	return o.kind == m.kind && o.name == m.name && o.At("metadata").At("namespace").Value == m.At("metadata").At("namespace").Value
}

func (k *cluster) leave(file string) {
	if !slices.Contains(k.Others, file) {
		k.Others = append(k.Others, file)
	}
}

func (k *cluster) run(m manifest) {
	about := m.Entry
	if m.kind == "CronJob" {
		about = about.At("spec").At("jobTemplate")
	}
	if m.kind != "Pod" {
		about = about.At("spec").At("template")
	}
	p := pod{manifest: m, labels: about.At("metadata").At("labels"), spec: about.At("spec")}
	inside := p.spec.At("containers").Inside
	known := slices.ContainsFunc(k.pods, func(o pod) bool { return o.name == m.name })
	if known || !slices.ContainsFunc(inside, func(c *yaml.Entry) bool { return c.At("image").Value != "" }) {
		k.leave(m.file)
		return
	}
	for i, c := range inside {
		name := m.name
		if i > 0 {
			name += "-" + c.At("name").Value
		}
		p.services = append(p.services, name)
		k.add(m.file, entry(name, "", c.Line, p.asCompose(c, i)...))
		mine := k.find("", name)
		mine.names = nil
		for _, x := range c.At("ports").Inside {
			mine.Ports = append(mine.Ports, Port{Outside: x.At("hostPort").Value, Inside: x.At("containerPort").Value, Site: site(m.file, x.Line)})
		}
	}
	k.pods = append(k.pods, p)
}

func entry(key, value string, line int, inside ...*yaml.Entry) *yaml.Entry {
	return &yaml.Entry{Key: key, Value: value, Line: line, Inside: inside}
}

func (k *cluster) add(file string, service *yaml.Entry) {
	k.include(nil, "", file, entry("", "", 0, entry("services", "", 0, service)))
}

func (p pod) asCompose(c *yaml.Entry, i int) (r []*yaml.Entry) {
	for as, e := range map[string]*yaml.Entry{
		"image": c.At("image"), "entrypoint": c.At("command"), "command": c.At("args"), "pid": hosts(p.spec.At("hostPID")), "ipc": hosts(p.spec.At("hostIPC")),
	} {
		if e.Line > 0 {
			r = append(r, entry(as, e.Value, e.Line, e.Inside...))
		}
	}
	if h := p.spec.At("hostNetwork"); h.Value == "true" {
		r = append(r, entry("network_mode", "host", h.Line))
	} else if i > 0 {
		r = append(r, entry("network_mode", "service:"+p.name, c.Line))
	}
	r = append(r, entry("networks", "", 0, entry("", "cluster", c.Line)))
	r = append(r, limits(c.At("securityContext"), p.spec.At("securityContext"))...)
	env, given := environment(c)
	mounts, more := p.mounts(c)
	return append(append(r, env, entry("secrets", "", 0, append(given, more...)...)), mounts...)
}

func hosts(e *yaml.Entry) *yaml.Entry {
	if e.Value != "true" {
		return &yaml.Entry{}
	}
	return entry(e.Key, "host", e.Line)
}

func limits(own, ofPod *yaml.Entry) (r []*yaml.Entry) {
	for from, to := range map[string]string{"privileged": "privileged", "readOnlyRootFilesystem": "read_only", "runAsUser": "user"} {
		if e := own.At(from); e.Line > 0 {
			r = append(r, entry(to, e.Value, e.Line))
		} else if e := ofPod.At(from); e.Line > 0 {
			r = append(r, entry(to, e.Value, e.Line))
		}
	}
	for from, to := range map[string]string{"add": "cap_add", "drop": "cap_drop"} {
		if e := own.At("capabilities").At(from); e.Line > 0 {
			r = append(r, entry(to, "", e.Line, e.Inside...))
		}
	}
	if e := own.At("allowPrivilegeEscalation"); e.Value == "false" {
		r = append(r, entry("security_opt", "", e.Line, entry("", "no-new-privileges", e.Line)))
	}
	return r
}

func environment(c *yaml.Entry) (env *yaml.Entry, secrets []*yaml.Entry) {
	env = entry("environment", "", 0)
	for _, v := range c.At("env").Inside {
		if name := v.At("valueFrom").At("secretKeyRef").At("name"); name.Value != "" {
			secrets = append(secrets, entry("", name.Value, v.Line))
		} else if v.At("value").Value != "" {
			env.Inside = append(env.Inside, entry(v.At("name").Value, v.At("value").Value, v.Line))
		}
	}
	for _, v := range c.At("envFrom").Inside {
		if name := v.At("secretRef").At("name"); name.Value != "" {
			secrets = append(secrets, entry("", name.Value, v.Line))
		}
	}
	return env, secrets
}

func (p pod) mounts(c *yaml.Entry) (r, secrets []*yaml.Entry) {
	volumes, memory := entry("volumes", "", 0), entry("tmpfs", "", 0)
	for _, m := range c.At("volumeMounts").Inside {
		name, to := m.At("name").Value, m.At("mountPath").Value
		v := named(p.spec.At("volumes").Inside, name)
		from := cmp.Or(v.At("hostPath").At("path").Value, v.At("persistentVolumeClaim").At("claimName").Value)
		if slices.ContainsFunc(p.At("spec").At("volumeClaimTemplates").Inside, func(e *yaml.Entry) bool { return e.At("metadata").At("name").Value == name }) {
			from = name
		}
		if m.At("readOnly").Value == "true" {
			to += ":ro"
		}
		switch {
		case from != "":
			volumes.Inside = append(volumes.Inside, entry("", from+":"+to, m.Line))
		case v.At("emptyDir").Line > 0:
			memory.Inside = append(memory.Inside, entry("", to, m.Line))
		case v.At("secret").Line > 0:
			secrets = append(secrets, entry("", v.At("secret").At("secretName").Value, m.Line))
		}
	}
	return []*yaml.Entry{volumes, memory}, secrets
}

func named(list []*yaml.Entry, name string) *yaml.Entry {
	if i := slices.IndexFunc(list, func(e *yaml.Entry) bool { return e.At("name").Value == name }); i >= 0 {
		return list[i]
	}
	return &yaml.Entry{}
}

func (k *cluster) service(m manifest) {
	spec := m.At("spec")
	selector := spec.At("selector").Inside
	for _, p := range k.pods {
		if len(selector) == 0 || slices.ContainsFunc(selector, func(e *yaml.Entry) bool { return p.labels.At(e.Key).Value != e.Value }) {
			continue
		}
		first := k.find("", p.name)
		space := cmp.Or(m.At("metadata").At("namespace").Value, "default")
		first.names = append(first.names, m.name, m.name+"."+space, m.name+"."+space+".svc.cluster.local")
		for _, x := range spec.At("ports").Inside {
			c, inside := k.listens(p, cmp.Or(x.At("targetPort").Value, x.At("port").Value))
			port := Port{Inside: inside, Site: site(m.file, x.Line)}
			switch spec.At("type").Value {
			case "NodePort":
				port.Outside = cmp.Or(x.At("nodePort").Value, "?")
			case "LoadBalancer":
				port.Outside = x.At("port").Value
			}
			if port.Outside != "" || !slices.ContainsFunc(c.Ports, func(o Port) bool { return o.Inside == inside }) {
				c.Ports = append(c.Ports, port)
			}
		}
	}
}

func (k *cluster) listens(p pod, port string) (*Container, string) {
	for i, c := range p.spec.At("containers").Inside {
		for _, x := range c.At("ports").Inside {
			if number := x.At("containerPort").Value; port == number || port == x.At("name").Value {
				return k.find("", p.services[i]), number
			}
		}
	}
	return k.find("", p.name), port
}

func (k *cluster) values(m manifest) {
	written := entry("environment", "", 0, append(m.At("data").Inside, m.At("stringData").Inside...)...)
	for _, p := range k.pods {
		for i, c := range p.spec.At("containers").Inside {
			if uses(c, m) {
				k.add(m.file, entry(p.services[i], "", m.Line, written))
			}
		}
	}
}

func uses(c *yaml.Entry, m manifest) bool {
	ref := map[string]string{"Secret": "secret", "ConfigMap": "configMap"}[m.kind]
	return slices.ContainsFunc(c.At("env").Inside, func(e *yaml.Entry) bool { return e.At("valueFrom").At(ref+"KeyRef").At("name").Value == m.name }) ||
		slices.ContainsFunc(c.At("envFrom").Inside, func(e *yaml.Entry) bool { return e.At(ref+"Ref").At("name").Value == m.name })
}

func (k *cluster) ingress(m manifest) {
	c := k.find("", "ingress")
	if c == nil {
		k.Containers = append(k.Containers, newContainer("", "ingress", site(m.file, m.At("kind").Line)))
		c = &k.Containers[len(k.Containers)-1]
		c.names, c.Networks = nil, []string{"cluster"}
		c.Ports = append(c.Ports, Port{Outside: "80", Site: c.Site})
	}
	if tls := m.At("spec").At("tls"); tls.Line > 0 && len(c.Ports) == 1 {
		c.Ports = append(c.Ports, Port{Outside: "443", Site: site(m.file, tls.Line)})
	}
	k.sends(c, "", "any address", m.At("spec").At("defaultBackend"), m.file)
	for _, r := range m.At("spec").At("rules").Inside {
		for _, p := range r.At("http").At("paths").Inside {
			k.sends(c, r.At("host").Value, p.At("path").Value, p.At("backend"), m.file)
		}
	}
}

func (k *cluster) sends(from *Container, host, where string, backend *yaml.Entry, file string) {
	to := backend.At("service")
	name, port := to.At("name"), cmp.Or(to.At("port").At("number").Value, to.At("port").At("name").Value)
	for _, c := range k.Containers {
		if name.Value != "" && slices.Contains(c.names, name.Value) {
			from.join(Link{To: c.ID, Via: host + where, Port: port, Site: site(file, name.Line)})
		}
	}
}

func (k *cluster) place(dockers []string) {
	at := map[string][]string{}
	for _, d := range dockers {
		folder := path.Base(path.Dir(d))
		at[folder] = append(at[folder], path.Dir(d))
	}
	folder := path.Dir(k.pods[0].file)
	for _, p := range k.pods {
		for folder != "." && !strings.HasPrefix(p.file, folder+"/") {
			folder = path.Dir(folder)
		}
	}
	k.File = folder
	if folder == "." {
		k.File = k.pods[0].file
	}
	for i := range k.Containers {
		c := &k.Containers[i]
		image, _, _ := strings.Cut(path.Base(c.Image), ":")
		last := image[strings.LastIndexAny(image, "-_")+1:]
		for _, name := range []string{image, c.Name, last} {
			if homes := at[name]; len(homes) == 1 && !c.Data {
				c.homes = homes
				k.Borrowed = append(k.Borrowed, c.ID)
				break
			}
		}
	}
}
