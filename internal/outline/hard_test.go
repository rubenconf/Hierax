package outline

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func allOf(r *Reading) (all []string) {
	if r == nil {
		return nil
	}
	for _, x := range r.Routes {
		all = append(all, x.Method+" "+x.Path+" = "+short(x.Action))
	}
	for _, f := range r.Program.Functions {
		for _, c := range f.CallsTo {
			if !strings.Contains(f.Name, " ") && c.To.Table == "" {
				all = append(all, "call "+f.Name+" -> "+c.To.Name)
			}
		}
	}
	slices.Sort(all)
	return slices.Compact(all)
}

func TestHardCases(t *testing.T) {
	folders, _ := filepath.Glob("testdata/*/*")
	for _, folder := range folders {
		t.Run(filepath.Base(folder), func(t *testing.T) {
			files, want := []File{}, []string{}
			paths, _ := filepath.Glob(folder + "/*")
			for _, p := range paths {
				b, _ := os.ReadFile(p)
				if text := strings.ReplaceAll(string(b), "\r", ""); filepath.Ext(p) == ".txt" {
					want = strings.Split(strings.TrimSpace(text), "\n")
				} else {
					files = append(files, File{Path: filepath.Base(p), Text: text})
				}
			}
			got := allOf(Read(files))
			for _, x := range want {
				if strings.HasPrefix(x, "may ") {
					continue
				}
				if !slices.ContainsFunc(got, func(g string) bool { return g == x || strings.HasPrefix(g, x+" = ") }) {
					t.Error("missing:", x)
				}
			}
			for _, x := range got {
				if !slices.ContainsFunc(want, func(w string) bool { return w == x || w == "may "+x || strings.HasPrefix(x, w+" = ") }) {
					t.Error("false:", x)
				}
			}
		})
	}
}
