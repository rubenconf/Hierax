package code

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"hierax/internal/containers"
	"hierax/internal/folders"
	"hierax/internal/schema"
	"hierax/internal/webserver"
)

type Commit struct {
	ID    string
	Files fs.FS
	left  []string
}

func (c *Commit) Leaves(site string) bool {
	return slices.ContainsFunc(c.left, func(s string) bool {
		return strings.HasPrefix(site, s) && (strings.HasSuffix(s, "/") || len(site) == len(s) || site[len(s)] == ':')
	})
}

func LastCommit(ctx context.Context, folder string) (*Commit, error) {
	id, err := git(ctx, folder, nil, "rev-parse", "--short", "HEAD")
	if err != nil {
		return nil, errors.New("there is no commit in git to compare with")
	}
	list, err := git(ctx, folder, nil, "ls-tree", "-r", "-l", "-z", "HEAD")
	if err != nil {
		return nil, err
	}
	var names []string
	var asks bytes.Buffer
	for x := range strings.SplitSeq(string(list), "\x00") {
		about, name, _ := strings.Cut(x, "\t")
		fields := strings.Fields(about)
		if len(fields) != 4 || fields[1] != "blob" || !strings.HasPrefix(fields[0], "100") || !readable(name) {
			continue
		}
		if size, _ := strconv.Atoi(fields[3]); size > 10*maxFile {
			continue
		}
		names = append(names, name)
		fmt.Fprintln(&asks, fields[2])
	}
	if len(names) == 0 {
		return nil, errors.New("there is no code in the last commit")
	}
	blobs, err := git(ctx, folder, &asks, "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	files, err := pack(names, bufio.NewReader(bytes.NewReader(blobs)))
	if err != nil {
		return nil, err
	}
	return &Commit{strings.TrimSpace(string(id)), files, ignoredByGit(ctx, folder)}, nil
}

func pack(names []string, from *bufio.Reader) (fs.FS, error) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, n := range names {
		head, err := from.ReadString('\n')
		if err != nil {
			return nil, err
		}
		size, err := strconv.ParseInt(strings.TrimSpace(head[strings.LastIndex(strings.TrimSpace(head), " ")+1:]), 10, 64)
		if err != nil {
			return nil, err
		}
		w, err := z.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Store})
		if err != nil {
			return nil, err
		}
		if _, err := io.CopyN(w, from, size); err != nil {
			return nil, err
		}
		from.Discard(1)
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
}

func readable(name string) bool {
	ext, n := strings.ToLower(path.Ext(name)), path.Base(name)
	for d := path.Dir(name); d != "."; d = path.Dir(d) {
		if folders.Brought(d) || folders.Skip(d) && !versionFile.MatchString(n) {
			return false
		}
	}
	return languages[ext] != "" || spoken[ext] || helps[ext] || extension[ext] || versionFile.MatchString(n) || isManifest.MatchString(n) || n == "artisan" || strings.HasPrefix(n, ".env") || containers.IsFile(n) || containers.IsYAML(n) || schema.IsFile(n) || webserver.IsFile(n)
}
