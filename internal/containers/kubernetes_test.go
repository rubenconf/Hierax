package containers

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const app = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: notes
spec:
  template:
    metadata:
      labels: { app: notes, tier: web }
    spec:
      hostPID: true
      containers:
        - name: api
          image: example/notes-api:2
          ports:
            - { name: http, containerPort: 3000 }
          env:
            - name: DB_HOST
              value: store.default
            - name: DB_PASSWORD
              valueFrom: { secretKeyRef: { name: invented, key: password } }
          envFrom:
            - configMapRef: { name: settings }
          securityContext:
            privileged: true
            runAsUser: 1000
          volumeMounts:
            - { name: engine, mountPath: /engine }
            - { name: temporary, mountPath: /tmp }
        - name: proxy
          image: envoy:1
      volumes:
        - name: engine
          hostPath: { path: /var/run/docker.sock }
        - name: temporary
          emptyDir: {}
---
apiVersion: v1
kind: Service
metadata: { name: front }
spec:
  type: LoadBalancer
  selector: { app: notes }
  ports:
    - { port: 8080, targetPort: http }
---
apiVersion: v1
kind: ConfigMap
metadata: { name: settings }
data:
  QUEUE_URL: redis://queue:6379
`

const store = `kind: List
apiVersion: v1
items:
  - apiVersion: apps/v1
    kind: StatefulSet
    metadata: { name: postgres }
    spec:
      template:
        metadata: { labels: { app: postgres } }
        spec:
          containers:
            - name: postgres
              image: postgres:16
              volumeMounts: [ { name: data, mountPath: /var/lib/postgresql/data } ]
      volumeClaimTemplates:
        - metadata: { name: data }
  - apiVersion: v1
    kind: Service
    metadata: { name: store }
    spec: { selector: { app: postgres }, ports: [ { port: 5432 } ] }
  - apiVersion: v1
    kind: Secret
    metadata: { name: invented }
    stringData: { password: made-up }
`

const door = `apiVersion: networking.k8s.io/v1
kind: Ingress
metadata: { name: door }
spec:
  tls: [ { hosts: [ notes.example ] } ]
  rules:
    - host: notes.example
      http:
        paths:
          - path: /api
            pathType: Prefix
            backend: { service: { name: front, port: { number: 8080 } } }
`

const queue = `apiVersion: apps/v1
kind: Deployment
metadata: { name: queue }
spec:
  template:
    metadata: { labels: { app: queue } }
    spec: { containers: [ { name: redis, image: "redis:7" } ] }
---
apiVersion: v1
kind: Service
metadata: { name: queue }
spec: { selector: { app: queue }, ports: [ { port: 6379 } ] }
`

func aCluster() fstest.MapFS {
	return fstest.MapFS{
		"deploy/app.yaml":             {Data: []byte(app)},
		"deploy/data/store.yml":       {Data: []byte(store)},
		"deploy/door.yaml":            {Data: []byte(door)},
		"deploy/queue.yaml":           {Data: []byte(queue)},
		"deploy/other/more/app.yaml":  {Data: []byte(strings.Replace(app, "notes-api:2", "notes-api:3", 1))},
		"chart/Chart.yaml":            {Data: []byte("apiVersion: v2\nname: chart\n")},
		"chart/templates/deploy.yaml": {Data: []byte("apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: {{ .Values.name }}\n")},
		"notes-api/Dockerfile":        {Data: []byte("FROM node:24\n")},
		"notes-api/index.js":          {Data: []byte("start()\n")},
		"settings.yaml":               {Data: []byte("kind: other\n")},
	}
}

func TestReadKubernetes(t *testing.T) {
	s := Read(aCluster())
	if s == nil {
		t.Fatal("no containers were found")
	}
	var got []string
	for _, c := range s.Containers {
		line := fmt.Sprintf("%s %s", c.ID, c.Image)
		for _, p := range c.Ports {
			line += fmt.Sprintf(" | port %s>%s %s", p.Outside, p.Inside, p.Site)
		}
		for _, l := range c.Links {
			line += fmt.Sprintf(" | to %s:%s by %s", l.To, l.Port, l.Via)
		}
		for _, n := range slices.Concat(c.Powers, c.Keys) {
			line += " | " + n.Text + " " + n.Site
		}
		for _, m := range c.Mounts {
			line += fmt.Sprintf(" | %s %s>%s", m.Kind, m.From, m.To)
		}
		got = append(got, line)
	}
	want := []string{
		"notes example/notes-api:2 | port >3000 deploy/app.yaml:15 | port 8080>3000 deploy/app.yaml:44 | to postgres: by DB_HOST | to queue:6379 by QUEUE_URL | privileged deploy/app.yaml:24 | sees the processes of the computer deploy/app.yaml:10 | can talk to Docker deploy/app.yaml:27 | secret invented deploy/app.yaml:19 | password, with its value written in the file deploy/data/store.yml:24 | folder /var/run/docker.sock>/engine | memory >/tmp",
		"notes-proxy envoy:1 | sees the processes of the computer deploy/app.yaml:10",
		"ingress  | port 80> deploy/door.yaml:2 | port 443> deploy/door.yaml:5 | to notes:8080 by notes.example/api",
		"queue redis:7 | port >6379 deploy/queue.yaml:12",
		"postgres postgres:16 | port >5432 deploy/data/store.yml:20 | volume data>/var/lib/postgresql/data",
	}
	slices.Sort(got)
	slices.Sort(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if s.File != "deploy" || strings.Join(s.Others, " ") != "deploy/other/more/app.yaml chart/templates/deploy.yaml" {
		t.Errorf("file %s, others %v", s.File, s.Others)
	}
	if r := s.Runs("notes-api/index.js"); len(r) != 1 || r[0].ID != "notes" {
		t.Errorf("the code of notes-api runs in %v", r)
	}
	if c := s.find("", "notes-proxy"); c.Mode != "service:notes" || !slices.Equal(c.Networks, []string{"cluster"}) {
		t.Errorf("the second container of a pod shares the network of the first: %s %v", c.Mode, c.Networks)
	}
	if c := s.find("", "postgres"); strings.Join(c.Reach.Path, " ") != "notes postgres" && strings.Join(c.Reach.Path, " ") != "ingress postgres" {
		t.Errorf("postgres is reached through %v", c.Reach.Path)
	}
}

func TestKubernetesIsAnotherChoiceNextToCompose(t *testing.T) {
	files := aCluster()
	files["compose.yaml"] = &fstest.MapFile{Data: []byte("services:\n  notes:\n    build: notes-api\n")}
	if s := Read(files); s == nil || s.File != "compose.yaml" || strings.Join(s.Files(), " ") != "compose.yaml deploy" || s.Pick("deploy").Runs("notes-api/index.js") == nil {
		t.Errorf("%+v", s)
	}
}
