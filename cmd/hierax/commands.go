package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"hierax/internal/code"
	"hierax/internal/drawing"
	"hierax/internal/panel"
	"hierax/internal/repo"
	"hierax/internal/web"
)

const commandHelp = `
With a map open, from another terminal or from the chat:
  hierax map   <address>             tells the map as text
  hierax stranger <address>          shows what someone without an account reaches, and tells what they can do
  hierax tree  <address> [place]     lists the classes by folder and file; the place is a folder, a file or a class
  hierax show  <address> <what...>   changes what the page shows: api [address], access, account, checks, structure, data [table], versions, changes,
                                     map, or places of the code: folders, files, classes or "POST /orders"
  hierax paint <address> <from> [to] marks a place, or the path from one to another
  hierax simulate <address> <place> <place> [...]
                                     moves a pretend request through those places, in order: user, a container, a piece of the map. Nothing is sent
  hierax changes <address>           tells what the application does differently since the last commit, and
                                     which requests use the code that has changed
  hierax wait <address>              waits until something is written in the bar of the page, a question or another project, and tells it
  hierax open  <address>             opens its page in the browser again
  hierax clear <address>             removes what is marked
  hierax forget <address>            forgets the project that is open and deletes its saved map
  hierax cves  <address>             asks osv.dev for the known vulnerabilities of the packages in use:
                                     it sends their names and versions, and nothing else
  hierax behind <address>            asks the DNS who is behind each name the project uses: Cloudflare, Amazon...
                                     The names go to the DNS of this computer, and their public addresses to the one of Team Cymru
  hierax addresses <address>         asks the Docker of this computer which address each container has now. The page shows them;
                                     they are not saved, and this does not print them
  hierax docs <address> <name>       which endpoints an API has, or which tools an MCP server has, and which ones the project uses.
                                     It reads what the company or npm and PyPI publish; the package is not run
  hierax subdomains <address> <domain>
                                     finds the names under a domain in the public registers of certificates, crt.sh and Cert Spotter,
                                     which are sent the domain, and asks the DNS where each one leads. None is visited
  hierax ports <address> <server>
                                     tries every TCP port of a server, by its name or its address, and tells which ones are open. It
                                     connects and closes. The open ones that do not say what they are get a greeting, without
                                     user, password or data. Only for your servers, or the ones whose owner agrees

What Hierax cannot read in depth can be interpreted by the model you choose. It is marked as such, and only what is written in the code is kept:
  hierax pending <address>           gives the chat the next parts, with what there is to say about each one
  hierax models <address>            lists the models that can be used
  hierax interpret <address> <model> gives it the next parts, and waits for it
  hierax review <address>            gives the chat what to check before trusting the map, and the code of the next requests without access control
  hierax find <address> <text>       finds a text in the code of the project, also in a repository that is not on this computer
  hierax code <address> <file[:line]> tells the lines of a file, with the secrets hidden. Never a .env
  hierax learn <address> request <file:line> "GET /orders/{id}" [more]
                                     teaches how this project declares its requests, with a line of it and the whole request that line gives.
                                     Hierax looks for the same form in all the code. "GET /orders if index" is only for the lines
                                     that say index, or that do not choose
  hierax learn <address> group <file:line> "api"
                                     the same with a block that puts something before the addresses inside it
  hierax learn <address> under <file:line> "api/v3" <file or folder>
                                     everything in that file or folder is under that address, and that line says it
  hierax learn <address> access <file:line> "requireLogin" [file or folder]
                                     what stops a stranger where it is written, or in all of that file or folder
  hierax unlearn <address> <word, file or folder>
                                     forgets one of those lessons, or leaves that file or folder out of them
  hierax note <address> <kind> <what> <file:line> [request]
                                     notes what the chat has read by itself, of the project or of one of its requests. It is drawn as interpreted
The address is what the program prints when it opens. With -chat it is a name, such as map-50745, so that the key of the page is not read by the chat. "changes", "stranger" and "tree" also take a folder, and "stranger" a web, and then no map is needed.
`

func command(args []string) (text string, ok bool, err error) {
	if len(args) == 0 {
		return "", false, nil
	}
	rest := args[1:]
	switch {
	case args[0] == "version" && len(rest) == 0:
		text = version + "\n"
	case args[0] == "map" && len(rest) == 1:
		text, err = talk(rest[0], "GET", "/text", nil)
	case args[0] == "tree" && (len(rest) == 1 || len(rest) == 2):
		place := strings.Join(rest[1:], "")
		if !isMap(rest[0]) {
			text, err = treeOf(context.Background(), rest[0], place)
		} else {
			text, err = talk(rest[0], "GET", "/tree?place="+url.QueryEscape(place), nil)
		}
	case args[0] == "show" && len(rest) > 1:
		text, err = talk(rest[0], "POST", "/show", map[string][]string{"what": rest[1:]})
	case args[0] == "simulate" && len(rest) > 2:
		text, err = talk(rest[0], "POST", "/trip", map[string][]string{"places": rest[1:]})
	case args[0] == "stranger" && len(rest) == 1 && !isMap(rest[0]):
		text, err = strangerOf(context.Background(), rest[0])
	case args[0] == "stranger" && len(rest) == 1:
		text, err = talk(rest[0], "POST", "/show", map[string][]string{"what": {"stranger"}})
	case args[0] == "changes" && len(rest) == 1 && isFolder(rest[0]):
		text, err = changesOf(context.Background(), rest[0])
	case args[0] == "changes" && len(rest) == 1:
		text, err = talk(rest[0], "GET", "/changes", nil)
	case args[0] == "cves" && len(rest) == 1:
		text, err = talk(rest[0], "POST", "/cves", nil)
	case args[0] == "behind" && len(rest) == 1:
		text, err = talk(rest[0], "POST", "/behind", nil)
	case args[0] == "addresses" && len(rest) == 1:
		text, err = talk(rest[0], "POST", "/addresses", nil)
	case args[0] == "docs" && len(rest) == 2:
		text, err = talk(rest[0], "POST", "/docs", map[string]string{"name": rest[1]})
	case args[0] == "subdomains" && len(rest) == 2:
		text, err = talk(rest[0], "POST", "/subdomains", map[string]string{"server": rest[1]})
	case args[0] == "ports" && len(rest) == 2:
		text, err = portsOf(rest[0], rest[1])
	case args[0] == "wait" && len(rest) == 1:
		for text == "" && err == nil {
			text, err = talk(rest[0], "POST", "/wait", nil)
		}
	case args[0] == "open" && len(rest) == 1:
		var address string
		if address, err = wholeAddress(rest[0]); err == nil {
			openBrowser(address)
			text = "Opened in the browser.\n"
		}
	case args[0] == "clear" && len(rest) == 1:
		text, err = talk(rest[0], "POST", "/clear", nil)
	case args[0] == "forget" && len(rest) == 1:
		if text, err = talk(rest[0], "POST", "/erase", nil); err == nil {
			text = "Forgotten, and its saved map is deleted. The project itself is not touched.\n"
		}
	case args[0] == "pending" && len(rest) == 1:
		text, err = talk(rest[0], "POST", "/pending", nil)
	case args[0] == "models" && len(rest) == 1:
		text, err = models(rest[0])
	case args[0] == "interpret" && len(rest) == 2:
		text, err = interpretWith(rest[0], rest[1])
	case args[0] == "note" && (len(rest) == 4 || len(rest) == 5):
		text, err = talk(rest[0], "POST", "/note", map[string]string{"kind": rest[1], "what": rest[2], "site": rest[3], "of": strings.Join(rest[4:], "")})
	case args[0] == "learn" && len(rest) >= 4:
		o := map[string]any{"kind": rest[1], "site": rest[2], "says": rest[3:]}
		if rest[1] != "request" {
			o["says"], o["covers"] = rest[3:4], strings.Join(rest[4:], "")
		}
		text, err = talk(rest[0], "POST", "/learn", o)
	case args[0] == "unlearn" && len(rest) == 2:
		text, err = talk(rest[0], "POST", "/unlearn", map[string]string{"what": rest[1]})
	case args[0] == "review" && len(rest) == 1:
		text, err = talk(rest[0], "POST", "/review", nil)
	case args[0] == "code" && len(rest) == 2:
		text, err = talk(rest[0], "POST", "/code", map[string]string{"site": rest[1]})
	case args[0] == "find" && len(rest) == 2:
		text, err = talk(rest[0], "POST", "/find", map[string]string{"text": rest[1]})
	case args[0] == "paint" && (len(rest) == 2 || len(rest) == 3):
		o := map[string]string{"from": rest[1]}
		if len(rest) == 3 {
			o["to"] = rest[2]
		}
		text, err = talk(rest[0], "POST", "/paint", o)
	case strings.Contains(commandHelp, "  hierax "+args[0]+" ") && !isFolder(args[0]):
		err = fmt.Errorf("%q is not given what it needs: look at \"hierax help\"", args[0])
	default:
		return "", false, nil
	}
	return text, true, err
}

func models(address string) (string, error) {
	b, err := talk(address, "GET", "/models", nil)
	if err != nil {
		return "", err
	}
	var ms []struct{ Name, Company string }
	if err := json.Unmarshal([]byte(b), &ms); err != nil {
		return "", err
	}
	if len(ms) == 0 {
		return "There is none. Open Ollama or LM Studio, or type a key on the page.\n", nil
	}
	var r strings.Builder
	for _, m := range ms {
		where := "stays on this computer"
		if m.Company != "" {
			where = "the code is sent to " + m.Company
		}
		fmt.Fprintf(&r, "- %s: %s\n", m.Name, where)
	}
	return r.String(), nil
}

func interpretWith(address, model string) (string, error) {
	if _, err := talk(address, "POST", "/interpret", map[string]string{"model": model}); err != nil {
		return "", err
	}
	for {
		b, err := talk(address, "GET", "/unread", nil)
		if err != nil || !strings.Contains(b, " is working: ") {
			return strings.TrimSpace(b) + "\n", err
		}
		time.Sleep(time.Second)
	}
}

func portsOf(address, server string) (string, error) {
	if _, err := talk(address, "POST", "/ports", map[string]string{"server": server}); err != nil {
		return "", err
	}
	for {
		b, err := talk(address, "GET", "/ports", nil)
		if err != nil {
			return "", err
		}
		if b == "" {
			break
		}
		time.Sleep(time.Second)
	}
	all, err := talk(address, "GET", "/text", nil)
	_, text, found := strings.Cut(all, "OPEN PORTS of "+server)
	if err != nil || !found {
		return "", cmp.Or(err, fmt.Errorf("the map was closed before finishing"))
	}
	text, _, _ = strings.Cut(text, "\n\n")
	text, _, _ = strings.Cut(text, "\nOPEN PORTS of ")
	return "OPEN PORTS of " + server + text + "\n", nil
}

func isFolder(s string) bool {
	info, err := os.Stat(s)
	return err == nil && info.IsDir()
}

func readCode(ctx context.Context, where string) (*code.Result, string, error) {
	if x, ok := repo.Of(where); ok {
		r, err := repo.Read(ctx, x)
		return r, x.Name, err
	}
	r, err := code.Analyze(ctx, where)
	name, _ := filepath.Abs(where)
	return r, filepath.Base(name), err
}

func treeOf(ctx context.Context, where, place string) (string, error) {
	r, name, err := readCode(ctx, where)
	if err != nil {
		return "", err
	}
	return drawing.FromCode(r, name).Tree(place)
}

func strangerOf(ctx context.Context, where string) (string, error) {
	where, err := panel.Where(where)
	if err != nil {
		return "", err
	}
	if _, code := repo.Of(where); !code && !isFolder(where) {
		r, err := web.Analyze(ctx, where, web.Options{Pause: 20 * time.Millisecond})
		if err != nil {
			return "", err
		}
		h := drawing.FromWeb(r, r.URL)
		return h.Strangers(h.OfSystem(r.URL, nil, nil, nil, drawing.Hosting{}), nil, nil, drawing.Hosting{}).Text(), nil
	}
	return strangerOfCode(ctx, where)
}

func strangerOfCode(ctx context.Context, where string) (string, error) {
	r, name, err := readCode(ctx, where)
	if err != nil {
		return "", err
	}
	if r.Empty() {
		return "", errors.New("there is no code here that can be read")
	}
	h := drawing.FromCode(r, name)
	d := h.OfSystem(name, r.Containers, r.Reach, r.Data, drawing.Hosting{})
	return h.Strangers(d, r.Containers, r.Data, drawing.Hosting{}).Text(), nil
}

func changesOf(ctx context.Context, folder string) (string, error) {
	commit, err := code.LastCommit(ctx, folder)
	if err != nil {
		return "", err
	}
	was, err := code.AnalyzeFS(ctx, commit.Files)
	if err != nil {
		return "", err
	}
	is, err := code.Analyze(ctx, folder)
	if err != nil {
		return "", err
	}
	before, now := drawing.FromCode(was, folder), drawing.FromCode(is, folder)
	before.Leaves = commit.Leaves
	return drawing.ChangesText("the last commit ("+commit.ID+")", now.Effects(before), now.Since(before)), nil
}

func talk(address, method, route string, payload any) (string, error) {
	address, err := wholeAddress(address)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Fragment == "" {
		return "", fmt.Errorf("the address must be the one Hierax prints when it opens, in full")
	}
	b, _ := json.Marshal(payload)
	q, err := http.NewRequest(method, "http://"+u.Host+route, bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	q.Header.Set("X-Hierax", u.Fragment)
	r, err := (&http.Client{Timeout: time.Minute}).Do(q)
	if err != nil {
		return "", fmt.Errorf("Hierax does not answer: it may have been closed")
	}
	defer r.Body.Close()
	text, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if r.StatusCode >= 400 {
		return "", fmt.Errorf("%s", strings.TrimSpace(string(text)))
	}
	return string(text), nil
}
