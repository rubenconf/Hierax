package docs

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"hierax/internal/scripts"
)

const (
	biggestFile = 3 << 20
	biggestAll  = 60 << 20
)

var (
	fromNPM  = regexp.MustCompile(`^(npx|bunx|pnpm|yarn|npm)$`)
	fromPyPI = regexp.MustCompile(`^(uvx|pipx|uv)$`)
	aPackage = regexp.MustCompile(`^(@[\w.-]+/)?[\w.-]+$`)
	aVersion = regexp.MustCompile(`^\d[\w.+-]*$`)
	notCode  = regexp.MustCompile(`(^|/)(tests?|__tests__|node_modules|examples?)/|\.(test|spec|min)\.|\.d\.ts$`)

	errNoPackage = errors.New("it is not a package of npm or PyPI: its tools are only known by connecting to it, and Hierax does not")
	errNoTools   = errors.New("its tools were not found in the code of its package")
)

func packageOf(runs string) (maker, name, version string) {
	command, name, _ := strings.Cut(runs, " ")
	if i := strings.LastIndex(name, "@"); i > 0 {
		name, version = name[:i], name[i+1:]
	}
	if before, after, is := strings.Cut(name, "=="); is {
		name, version = before, after
	}
	if !aPackage.MatchString(name) {
		return "", "", ""
	}
	if !aVersion.MatchString(version) {
		version = ""
	}
	switch {
	case fromNPM.MatchString(command):
		return "npm", name, version
	case fromPyPI.MatchString(command):
		return "PyPI", name, version
	}
	return "", "", ""
}

func (l *Library) OfServer(ctx context.Context, runs string) (*Sheet, error) {
	maker, name, version := packageOf(runs)
	var address, found string
	var err error
	switch maker {
	case "npm":
		address, found, err = l.inNPM(ctx, name, version)
	case "PyPI":
		address, found, err = l.inPyPI(ctx, name, version)
	default:
		return nil, errNoPackage
	}
	if err != nil {
		return nil, err
	}
	b, err := l.get(ctx, address)
	if err != nil {
		return nil, err
	}
	files, err := unpack(b)
	if err != nil {
		return nil, err
	}
	s := &Sheet{From: maker + " " + name, Version: found, Endpoints: []Endpoint{}}
	for _, t := range scripts.Offered(files) {
		if !slices.ContainsFunc(s.Endpoints, func(e Endpoint) bool { return e.Path == t.Name }) {
			s.Endpoints = append(s.Endpoints, Endpoint{Method: scripts.Tool, Path: t.Name, Takes: told(t.Takes), Gives: []string{}})
		}
	}
	if len(s.Endpoints) == 0 {
		return nil, errNoTools
	}
	return s, nil
}

func (l *Library) inNPM(ctx context.Context, name, version string) (address, found string, err error) {
	var p struct {
		Version string
		Dist    struct{ Tarball string }
	}
	err = l.getJSON(ctx, l.npm+strings.Replace(name, "/", "%2F", 1)+"/"+cmp.Or(version, "latest"), &p)
	return p.Dist.Tarball, p.Version, err
}

func (l *Library) inPyPI(ctx context.Context, name, version string) (address, found string, err error) {
	var p struct {
		Info struct{ Version string }
		URLs []struct{ PackageType, URL string }
	}
	place := l.pypi + url.PathEscape(name)
	if version != "" {
		place += "/" + version
	}
	if err = l.getJSON(ctx, place+"/json", &p); err != nil {
		return "", "", err
	}
	for _, u := range p.URLs {
		if strings.HasSuffix(u.URL, ".tar.gz") {
			return u.URL, p.Info.Version, nil
		}
	}
	return "", "", errNoTools
}

func unpack(b []byte) (files []scripts.File, err error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	left := int64(biggestAll)
	t := tar.NewReader(io.LimitReader(z, 4*biggestAll))
	for {
		h, err := t.Next()
		if err != nil {
			return files, nil
		}
		name := path.Clean(h.Name)
		if h.Typeflag != tar.TypeReg || h.Size > biggestFile || h.Size > left || notCode.MatchString(name) || !isCode(name) {
			continue
		}
		text, err := io.ReadAll(t)
		if err != nil {
			return files, nil
		}
		left -= h.Size
		files = append(files, scripts.File{Path: name, Text: string(text)})
	}
}

func isCode(name string) bool {
	return slices.Contains([]string{".js", ".mjs", ".cjs", ".ts", ".py"}, path.Ext(name))
}
