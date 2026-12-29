package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const mapPrefix = "map-"

func addressFile(name string) (string, error) {
	port, isName := strings.CutPrefix(name, mapPrefix)
	if _, err := strconv.ParseUint(port, 10, 16); err != nil || !isName {
		return "", fmt.Errorf("%q is not the name of a map", name)
	}
	folder, err := os.UserCacheDir()
	return filepath.Join(folder, "hierax", name), err
}

func hideAddress(address string) (name string, forget func(), err error) {
	u, err := url.Parse(address)
	if err != nil {
		return "", nil, err
	}
	name = mapPrefix + u.Port()
	file, err := addressFile(name)
	if err != nil {
		return "", nil, err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return "", nil, err
	}
	os.Remove(file)
	if err := os.WriteFile(file, []byte(address), 0o600); err != nil {
		return "", nil, err
	}
	return name, func() { os.Remove(file) }, nil
}

func isMap(s string) bool {
	_, err := addressFile(s)
	return err == nil && !isFolder(s) || strings.Contains(s, "#")
}

func wholeAddress(s string) (string, error) {
	file, err := addressFile(s)
	if err != nil {
		return s, nil
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("%s is not open: it may have been closed", s)
	}
	return string(b), nil
}
