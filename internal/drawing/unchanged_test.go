package drawing

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"hierax/internal/code"
)

func TestNothingChangedSinceTheCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is missing")
	}
	folder := t.TempDir()
	for name, text := range map[string]string{
		"CMakeLists.txt":     "project(clock)\nadd_subdirectory(src)\n",
		"cmake/Things.cmake": "FetchContent_Declare(queue GIT_REPOSITORY https://example.org/queue GIT_TAG v1.2.3)\n",
		"src/CMakeLists.txt": "add_executable(clock main.cpp)\n",
		"src/main.cpp":       "int main() { return 0; }\n",
		"web/package.json":   `{"dependencies":{"cart":"1.0.0"}}`,
		"requirements.txt":   "flask==2.0.1\n",
	} {
		os.MkdirAll(filepath.Dir(filepath.Join(folder, name)), 0o700)
		os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=x", "-c", "user.email=x@example.org", "commit", "-qm", "first"}} {
		if out, err := exec.Command("git", append([]string{"-C", folder}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	commit, err := code.LastCommit(t.Context(), folder)
	if err != nil {
		t.Fatal(err)
	}
	was, err := code.AnalyzeFS(t.Context(), commit.Files)
	if err != nil {
		t.Fatal(err)
	}
	is, err := code.Analyze(t.Context(), folder)
	if err != nil {
		t.Fatal(err)
	}
	before, now := FromCode(was, "clock"), FromCode(is, "clock")
	if len(is.Packages) < 3 {
		t.Fatalf("packages = %+v", is.Packages)
	}
	if changes, effects := now.Since(before), now.Effects(before); len(changes) != 0 || len(effects) != 0 {
		t.Errorf("changes = %+v, effects = %+v", changes, effects)
	}
}
