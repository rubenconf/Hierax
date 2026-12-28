package code

import (
	"bytes"
	"hash/fnv"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"hierax/internal/containers"
	"hierax/internal/folders"
	"hierax/internal/schema"
	"hierax/internal/webserver"
)

var versionFile = regexp.MustCompile(`^.+\.cmake$`)

func Stamps(root string, ignored []string) map[string]string {
	r := map[string]string{}
	filepath.WalkDir(root, func(route string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if rel, _ := filepath.Rel(root, route); rel != "." && (folders.Skip(filepath.ToSlash(rel)) || slices.Contains(ignored, filepath.ToSlash(rel)) || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(route))
		if languages[ext] == "" && !extension[ext] && !versionFile.MatchString(d.Name()) && !isManifest.MatchString(d.Name()) && !containers.IsFile(d.Name()) && !containers.IsYAML(d.Name()) && !schema.IsFile(d.Name()) && !webserver.IsFile(d.Name()) {
			return nil
		}
		if info, err := d.Info(); err == nil {
			r[route] = strconv.FormatInt(info.ModTime().UnixNano(), 36) + " " + strconv.FormatInt(info.Size(), 36)
		}
		return nil
	})
	return r
}

func (r *Result) print(file string, text []byte) {
	if r.Prints == nil {
		r.Prints = map[string]uint64{}
	}
	h := fnv.New64a()
	h.Write(bytes.ReplaceAll(text, []byte("\r"), nil))
	r.Prints[file] = h.Sum64()
}
