//go:build !windows

package pick

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"
)

func commands(start string) [][]string {
	if runtime.GOOS == "darwin" {
		return [][]string{{"osascript", "-e", "on run argv", "-e", "activate", "-e", `POSIX path of (choose folder with prompt "Project folder" default location (POSIX file (item 1 of argv)))`, "-e", "end run", start}}
	}
	return [][]string{
		{"zenity", "--file-selection", "--directory", "--title=Project folder", "--filename=" + start + "/"},
		{"kdialog", "--getexistingdirectory", start},
	}
}

func choose(start string) (string, error) {
	for _, c := range commands(start) {
		out, err := exec.Command(c[0], c[1:]...).Output()
		if errors.Is(err, exec.ErrNotFound) {
			continue
		}
		return strings.TrimSpace(string(out)), nil
	}
	return "", ErrMissing
}
