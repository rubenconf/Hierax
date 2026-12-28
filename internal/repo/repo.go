package repo

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"hierax/internal/code"
)

const (
	longest  = 10 * time.Minute
	largest  = 1 << 30
	leftover = "hierax-repo-"
)

type Repo struct{ URL, Branch, Name string }

var (
	hosts    = []string{"github.com", "gitlab.com", "bitbucket.org", "codeberg.org"}
	short    = regexp.MustCompile(`^[\w.-]+@([\w.-]+):([^/].*)$`)
	inBranch = regexp.MustCompile(`^(.+?)/(?:-/)?(?:tree|blob|src/branch|src)/([^/]+)`)
)

func Of(address string) (Repo, bool) {
	if m := short.FindStringSubmatch(address); m != nil {
		address = "ssh://" + strings.TrimSuffix(address, ":"+m[2]) + "/" + m[2]
	}
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || !slices.Contains([]string{"http", "https", "ssh"}, u.Scheme) {
		return Repo{}, false
	}
	known, at, branch := slices.Contains(hosts, strings.TrimPrefix(u.Host, "www.")), strings.Trim(u.Path, "/"), ""
	if known {
		if m := inBranch.FindStringSubmatch(at); m != nil {
			at, branch = m[1], m[2]
		}
		if names := strings.Split(at, "/"); len(names) > 2 && u.Host != "gitlab.com" {
			at = strings.Join(names[:2], "/")
		}
	}
	if !strings.HasSuffix(at, ".git") && u.Scheme != "ssh" && !(known && strings.Contains(at, "/")) {
		return Repo{}, false
	}
	u.Path, u.RawPath, u.RawQuery, u.Fragment = "/"+at, "", "", ""
	return Repo{u.String(), branch, strings.TrimSuffix(path.Base(at), ".git")}, true
}

func Read(ctx context.Context, r Repo) (*code.Result, error) {
	if u, err := url.Parse(r.URL); err != nil {
		return nil, err
	} else if _, secret := u.User.Password(); secret || u.User != nil && u.Scheme != "ssh" {
		return nil, errors.New("the address carries a key: give it without it, git already knows how to sign in")
	}
	sweep()
	folder, err := os.MkdirTemp("", leftover)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(folder)
	ctx, stop := context.WithTimeout(ctx, longest)
	defer stop()
	if err := download(ctx, r, folder); err != nil {
		return nil, err
	}
	commit, err := code.LastCommit(ctx, folder)
	if err != nil {
		return nil, err
	}
	return code.AnalyzeFS(ctx, commit.Files)
}

func download(ctx context.Context, r Repo, folder string) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	args := []string{"-c", "protocol.allow=never", "-c", "protocol.http.allow=always", "-c", "protocol.https.allow=always", "-c", "protocol.ssh.allow=always",
		"clone", "--bare", "--depth=1", "--single-branch", "--no-tags", "--template=", "--quiet"}
	if r.Branch != "" {
		args = append(args, "--branch="+r.Branch)
	}
	c := exec.CommandContext(ctx, "git", append(args, "--", r.URL, folder)...)
	c.Env = append(os.Environ(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	c.WaitDelay = 2 * time.Second
	var says bytes.Buffer
	c.Stderr = &says
	go func() {
		for ctx.Err() == nil {
			if size(folder) > largest {
				stop(errors.New("the repository is too large: download it and give its folder"))
			}
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		}
	}()
	err := c.Run()
	switch {
	case err == nil:
		return nil
	case errors.Is(err, exec.ErrNotFound):
		return errors.New("git is needed to read a repository by its address: install it, or give a folder")
	case ctx.Err() != nil:
		return context.Cause(ctx)
	}
	return why(says.String())
}

func why(says string) error {
	for part, reason := range map[string]string{
		"Remote branch":           "the repository has no branch with that name",
		"Could not resolve host":  "that server is not found",
		"could not read Username": "the repository does not exist, or it is private and git has no access to it on this computer",
		"not found":               "the repository does not exist, or it is private and git has no access to it on this computer",
		"Authentication failed":   "git has no access to that repository on this computer",
		"Permission denied":       "git has no access to that repository on this computer",
		"Host key verification":   "this computer does not know that server yet: connect to it once with ssh",
	} {
		if strings.Contains(says, part) && !(part == "not found" && strings.Contains(says, "Remote branch")) {
			return errors.New(reason)
		}
	}
	lines := strings.Split(strings.TrimSpace(says), "\n")
	return errors.New(cmp.Or(strings.TrimPrefix(lines[len(lines)-1], "fatal: "), "the repository could not be downloaded"))
}

func size(folder string) (total int64) {
	filepath.WalkDir(folder, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if i, err := d.Info(); err == nil {
				total += i.Size()
			}
		}
		return nil
	})
	return total
}

func sweep() {
	old, _ := filepath.Glob(filepath.Join(os.TempDir(), leftover+"*"))
	for _, f := range old {
		if i, err := os.Stat(f); err == nil && time.Since(i.ModTime()) > 24*time.Hour {
			os.RemoveAll(f)
		}
	}
}
