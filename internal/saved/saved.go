package saved

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"hierax/internal/drawing"
	"hierax/internal/forms"
	"hierax/internal/interpret"
)

const format = 1

type Map struct {
	Format  int              `json:"format"`
	Drawing *drawing.Drawing `json:"drawing"`
	Asked   [][2]string      `json:"asked"`
	Kept
}

type Kept struct {
	Prints   map[string]uint64   `json:"prints,omitempty"`
	Reviewed []string            `json:"reviewed,omitempty"`
	Read     []uint64            `json:"read,omitempty"`
	Found    []interpret.Finding `json:"found,omitempty"`
	Forms    []forms.Form        `json:"forms,omitempty"`
}

var (
	unsafe = regexp.MustCompile(`[^a-z0-9]+`)
	own    = regexp.MustCompile(`^[a-z0-9-]+-[0-9a-f]{8}\.json$`)
)

func Folder() string {
	file, err := os.Executable()
	if err != nil {
		return ""
	}
	d := filepath.Dir(file)
	if filepath.Base(d) == "bin" {
		d = filepath.Dir(d)
	}
	return filepath.Join(d, "maps")
}

func file(folder, project string) string {
	path, err := filepath.Abs(project)
	if strings.Contains(project, "://") {
		path = project
	}
	if folder == "" || err != nil {
		return ""
	}
	name := strings.Trim(unsafe.ReplaceAllString(strings.ToLower(filepath.Base(path)), "-"), "-")
	mark := sha256.Sum256([]byte(path))
	return filepath.Join(folder, fmt.Sprintf("%s-%x.json", cmp.Or(name, "map"), mark[:4]))
}

func Load(folder, project string) *Map {
	b, err := os.ReadFile(file(folder, project))
	var m Map
	if err != nil || json.Unmarshal(b, &m) != nil || m.Format != format || m.Drawing == nil {
		return nil
	}
	return &m
}

func Save(folder, project string, d *drawing.Drawing, asked [][2]string, kept Kept) error {
	name := file(folder, project)
	if name == "" {
		return nil
	}
	b, err := json.MarshalIndent(Map{format, d.ForDisk(), asked, kept}, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(name+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(name+".new", name)
}

func Delete(folder, project string) error {
	if err := os.Remove(file(folder, project)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
