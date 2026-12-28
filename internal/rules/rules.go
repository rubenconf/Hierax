package rules

import (
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/folders"
)

type Table struct {
	Name     string   `json:"name"`
	Of       string   `json:"of"`
	Rows     string   `json:"rows"`
	Site     string   `json:"site"`
	Secured  bool     `json:"secured"`
	Anyone   []string `json:"anyone"`
	SignedIn []string `json:"signedIn"`
}

const maxFile = 5 << 20

var (
	supabaseSQL  = regexp.MustCompile(`(?:^|/)supabase/.*\.sql$`)
	firebaseFile = regexp.MustCompile(`\.rules$`)
	realtimeFile = regexp.MustCompile(`(?:^|/)database\.rules\.json$`)
)

func Read(root fs.FS) []Table {
	sql, firebase := &project{tables: map[string]*table{}}, collections{}
	fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if name != "." && folders.Skip(name) {
				return fs.SkipDir
			}
			return nil
		}
		read := map[string]func(name, text string){".sql": sql.file, ".rules": firebase.rules, ".json": firebase.realtime}[path.Ext(name)]
		info, err := d.Info()
		if !supabaseSQL.MatchString(name) && !firebaseFile.MatchString(name) && !realtimeFile.MatchString(name) || err != nil || !info.Mode().IsRegular() || info.Size() > maxFile {
			return nil
		}
		if b, err := fs.ReadFile(root, name); err == nil {
			read(name, string(b))
		}
		return nil
	})
	r := append(sql.result(), firebase.result()...)
	slices.SortStableFunc(r, func(a, b Table) int { return strings.Compare(a.Name, b.Name) })
	return r
}

func (t *Table) Say(verbs []string) string {
	if len(verbs) == 1 && verbs[0] == "add" {
		return "add " + t.Rows + " to " + t.Name
	}
	return strings.Join(verbs, ", ") + " all the " + t.Rows + " of " + t.Name
}
