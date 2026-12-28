package code

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestVersions(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "cmake"), 0o700)
	for n, text := range map[string]string{
		"requirements.txt":  "# notes\nflask==2.0.1\nrequests[socks] == 2.25.0 ; python_version > '3'\nloose>=1\n",
		"uv.lock":           "[[package]]\nname = \"jinja2\"\nversion = \"3.1.2\"\nsource = { registry = \"x\" }\n",
		"go.mod":            "module example.org/x\n\ngo 1.22\n\nrequire (\n\tgolang.org/x/net v0.1.0\n\tgithub.com/a/b v1.2.3 // indirect\n)\n",
		"yarn.lock":         "# yarn lockfile v1\n\n\"@babel/core@^7.0.0\", \"@babel/core@^7.1.0\":\n  version \"7.1.2\"\n  resolved \"x\"\n\nlodash@^4.17.0:\n  version \"4.17.15\"\n",
		"pnpm-lock.yaml":    "packages:\n\n  '@vue/shared@3.4.0':\n    resolution: {}\n\n  vite@5.0.0(sass@1.0.0):\n    resolution: {}\n",
		"CMakeLists.txt":    "FetchContent_Declare(json\n  GIT_REPOSITORY https://example.org/json.git\n  GIT_TAG main)\n",
		"cmake/Codec.cmake": "file(ARCHIVE_EXTRACT INPUT x)\n",
		"cmake/Deps.cmake":  "set(NET_TAG \"v0.15.0\")\nFetchContent_Declare(net\n    GIT_REPOSITORY https://example.org/net.git\n    GIT_TAG ${NET_TAG}\n    GIT_SHALLOW TRUE)\n",
	} {
		os.WriteFile(filepath.Join(root, filepath.FromSlash(n)), []byte(text), 0o600)
	}
	r, err := Analyze(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range r.Packages {
		s := p.Ecosystem + " " + p.Name + " " + p.Version + " " + p.Site
		if p.Direct {
			s += " direct"
		}
		got = append(got, s)
	}
	expected := []string{
		" Codec  cmake/Codec.cmake:1 direct", "GIT https://example.org/json  CMakeLists.txt:1 direct",
		"GIT https://example.org/net v0.15.0 cmake/Deps.cmake:2 direct",
		"Go github.com/a/b 1.2.3 go.mod:7", "Go golang.org/x/net 0.1.0 go.mod:6 direct",
		"PyPI flask 2.0.1 requirements.txt:2 direct", "PyPI jinja2 3.1.2 uv.lock:2", "PyPI loose 1 requirements.txt:4 direct", "PyPI requests 2.25.0 requirements.txt:3 direct",
		"npm @babel/core 7.1.2 yarn.lock:3", "npm @vue/shared 3.4.0 pnpm-lock.yaml:3", "npm lodash 4.17.15 yarn.lock:7", "npm vite 5.0.0 pnpm-lock.yaml:6",
	}
	if !slices.Equal(got, expected) {
		t.Errorf("packages = %q", got)
	}
}

func TestVersionsInAnyFolder(t *testing.T) {
	root := t.TempDir()
	for n, text := range map[string]string{
		"web/package.json":              `{"dependencies": {"react": "^15.4.2", "left-pad": "1.0.0", "own": "workspace:*"}, "devDependencies": {"jest": "^20.0.0"}}`,
		"api/pom.xml":                   "<project><parent><groupId>org.boot</groupId><artifactId>parent</artifactId><version>1.5.3</version></parent><properties><gson.version>2.8.0</gson.version></properties><dependencies><dependency><groupId>org.boot</groupId><artifactId>web</artifactId></dependency><dependency><groupId>g</groupId><artifactId>gson</artifactId><version>${gson.version}</version></dependency></dependencies></project>",
		"jobs/build.gradle":             "plugins { id 'org.spring' version '2.6.3' }\next.orm = '5.1'\ndependencies {\n  implementation 'org.spring:web'\n  testImplementation \"org.db:orm:$orm\"\n}\n",
		"net/App.csproj":                `<Project><ItemGroup><PackageReference Include="Npgsql" Version="4.1.9" /><PackageReference Include="Central" /></ItemGroup></Project>`,
		"net/Directory.Packages.props":  `<Project><PackageVersion Include="Central" Version="3.0.0" /></Project>`,
		"web/index.html":                `<script src="https://cdn.jsdelivr.net/npm/vue@2.6.10/dist/vue.js"></script><script src="https://cdnjs.cloudflare.com/ajax/libs/moment.js/2.18.1/moment.min.js"></script>`,
		"web/js/jquery-1.10.2.min.js":   "x",
		"db/Dockerfile":                 "FROM postgres:9.6.24-alpine AS base\nFROM nginx:1\n",
		"py/pyproject.toml":             "[project]\ndependencies = [\n  \"fastapi[all]<1.0,>=0.114.2\",\n]\n",
		"web/node_modules/x/bower.json": "{}",
		"tests/package.json":            `{"dependencies": {"unused": "1.0.0"}}`,
	} {
		os.MkdirAll(filepath.Join(root, filepath.Dir(filepath.FromSlash(n))), 0o700)
		os.WriteFile(filepath.Join(root, filepath.FromSlash(n)), []byte(text), 0o600)
	}
	r, err := Analyze(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range r.Packages {
		got = append(got, strings.Join(strings.Fields(p.Name+" "+p.Version+" "+p.Range), " "))
	}
	want := []string{"nginx 1", "postgresql 9.6.24", "g:gson 2.8.0", "org.boot:web 1.5.3", "org.db:orm 5.1", "org.spring:web 2.6.3", "Central 3.0.0", "Npgsql 4.1.9", "fastapi 0.114.2 <1.0,>=0.114.2",
		"jest 20.0.0 ^20.0.0", "jquery 1.10.2", "left-pad 1.0.0", "moment 2.18.1", "own workspace:*", "react 15.4.2 ^15.4.2", "vue 2.6.10"}
	if !slices.Equal(got, want) {
		t.Errorf("packages = %q", got)
	}
}
