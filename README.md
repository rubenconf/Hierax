# Hierax

**See what a stranger can do in your app.**

Hierax, Greek for "hawk", reads a project, or looks at a running web, and draws how it works: screens, addresses, code, tables, containers and ports.
Then it draws what someone without an account reaches: an arrow from whoever connects to each open request, and from there to the tables it reads, with their columns.

![An example bookshop: anyone can delete a book and read the customers](docs/pictures/stranger.png)

It is a skill for Claude Code. The page shows and the chat explains. It is also a program that works on its own.

## Start

1. Take the file for your computer from the [releases](https://github.com/rubenconf/Hierax/releases) (`hierax-windows-amd64`, `hierax-darwin-arm64`, `hierax-linux-amd64`…) and compare it with `SHA256SUMS`.
2. Unpack it in the folder of your skills. From `~/.claude/skills` (create it if it is not there): `tar -xzf ../../Downloads/hierax-….tar.gz`
3. In your project, ask Claude Code: *"what can a stranger do in my app?"* or write `/hierax`. With the map open, the bar at the top takes questions too: they are answered in the chat.

There is nothing else to install. Without Claude Code: `hierax <folder, repository or web>` opens the map, and `hierax stranger <folder>` only prints the list:

```
Anyone, without an account, can:
- Connect to database, port 5432 (docker-compose.yml:7)
No check was found: perhaps anyone can. Read the code before saying it:
- Delete an order (DELETE /api/orders/{id} src/OrderController.java:18)
- Create an order (POST /api/orders src/OrderController.java:14)
With any account, besides. Whether each one only reaches what is theirs is not known:
- Read orders (GET /api/orders src/OrderController.java:10)
```

The code does not have to be on your computer: `hierax https://github.com/owner/name` reads a repository of GitHub, GitLab, Bitbucket, Codeberg or your own server (ending in `.git`). It needs git, and a private one works if git can already sign in.

## What it shows

The pictures are of [`samples/bookshop`](samples), an invented application with a React page and a Python API in separate containers. Try it with `hierax samples/bookshop`.

**The whole system**: who connects, what is in front, each container with its networks and ports, the databases and the services outside.

![Containers, networks, ports and outside services](docs/pictures/system.png)

**Inside a container**, getting closer: the addresses of the API, which ones have no access control, and the code behind them.

![The addresses inside the container of the API](docs/pictures/container.png)

**The API**: which screen asks for each address, and which tables it reaches.

![From the screens to the addresses and the tables](docs/pictures/api.png)

**The tables**, with their columns and how they point at each other.

![Six tables and their relations](docs/pictures/tables.png)

**The known CVEs** of each container and library, and the version that fixes them.

![Containers and libraries with their known CVEs](docs/pictures/cve.png)

**Subdomains, ports and who is behind each name**, by pressing a piece.

![The subdomains around the web, and its panel](docs/pictures/subdomains.png)

**The way of a request**, when the chat explains it: what buying a book writes, step by step.

![From the order to the table it writes](docs/pictures/path.png)

## What it reads

| | |
|---|---|
| Followed from the request to the table | PHP (Laravel, Symfony, Slim, CodeIgniter, FastRoute, routers written by hand), JavaScript and TypeScript (Next.js with its server actions, SvelteKit, Nuxt, Remix and React Router, TanStack Start, tRPC, Convex, functions of Firebase, Supabase and Vercel, GraphQL, Express, Hono, Fastify, NestJS, Bun), Python (FastAPI, Django, Flask), Java and Kotlin (Spring), C#, Go, Rust, C++, Ruby (Rails), Elixir (Phoenix) |
| Who calls whom, but not yet the addresses nor the tables | The rest of Ruby and Elixir, Scala, Groovy, Clojure, F#, Perl, Lua, Erlang |
| Data asked for by the page itself | The rules of Supabase and Firebase |
| What it connects to | Every API and service: what is asked of each one, the names of the data it is sent, which key it signs in with (never its value), from which line, and what else the same request reads. Also in a running web, from its own scripts |
| MCP | The servers the application uses, the tools it offers with what they read, write and ask for, and the servers set up for the coding assistant |
| Keys given away | Secret keys written in the code, or in what a running web sends. It says which and where, never the value |
| Rules of the web server | `.htaccess` and Apache, nginx, Caddy and IIS: what they close, what they ask a password for and where they send each address |
| Its own way of declaring requests | The model of the chat understands one line, and the program looks for the same form in all the code, in any language |
| What the program does not recognize | The model of the chat reads it: it reviews the requests without access control, finds the ones that are missing and notes them on the map. Each note is checked against its line and marked as interpreted |
| How it is deployed | Docker Compose, its networks, volumes and published ports, and the labels of Traefik. Kubernetes, from its files: what runs, what is open to the outside, which address goes to each one and which keys are written |
| Endpoints of an API | Ask the chat about an API or an MCP server: which of its endpoints or tools you use out of all it has, what they take and give, which ones are deprecated and which ones are not in its documentation |
| Addresses | The ones of each container and network of Docker, with the range, the mask and how many devices fit. If they are running on this computer, the real ones; if not, an example marked with ≈. |
| Packages | Versions of the lock files. The known CVEs, by itself, drawn in the CVE view: which container or folder uses each package, and the version that fixes it |
| A running web | Pages, addresses, links, who is in front of it, the usual addresses (`/admin`, `/backup`…), forgotten files, subdomains and open ports |

Addresses found in public applications, compared with the list each one publishes:

| | In its list | Found | False |
|---|---|---|---|
| Kavita (C#) | 575 | 575 | 0 |
| Komga (Kotlin) | 177 | 174 | 11 |
| Traccar (Java) | 131 | 131 | 0 |
| Woodpecker (Go) | 121 | 121 | 33 |
| Gotify (Go) | 43 | 43 | 0 |

"False" are addresses on the map that the application does not serve: in Woodpecker, the ones of pretend servers of its tests. Versions: Kavita `7acdd6b`, Komga `83356fe`, Traccar `ac5e002`, Woodpecker `995ece7` and Gotify `7a747e8`.

The second time is faster: what the AI reviewed is kept, with a checksum of each file (no code), and only what changed is reviewed again. It works with git or without it.

## What it does not do

- It never says that an application is secure. It says what it found, where, and what it did not look at.
- It does not know whether each user only reaches what is theirs. It tells you where to look.
- Laravel is only followed when it is at the root of the project, not in a folder inside it.
- "No check was found" can be wrong. It was 2 times out of 79 in the public projects it was tried on.
- It does not connect to an MCP server nor start one: the tools of the ones it uses are read in the package that npm or PyPI publish, without running it. Those of a remote server are not known. The tools that an application offers are read in TypeScript, JavaScript and Python.
- In a running web, what its server asks of others cannot be seen from outside. Only what the browser asks for is listed.
- Of Kubernetes only the files are read, never the cluster. Helm templates and what a NetworkPolicy closes are not read: the templates are listed as not drawn.
- The folders that git ignores are not read. Which ones they are is told with the limits of the reading.
- It does not attack, but it does make noise: opening a web tries usual addresses, files that should not be there and every port of its server. A firewall can notice it, warn someone or block you. It sends no data, does not sign in and says that it is Hierax. Use it only on what is yours, or with permission. `/hierax stealth example.com` makes a light visit: the page and its scripts, as a browser does, without guessing anything. It makes few requests, but it does not hide.

## What leaves your computer

When a project opens, two questions go out by themselves, without any code: the names and versions of its packages to osv.dev, for the known CVEs, and the names of the servers it uses to the DNS, and their addresses to the one of Team Cymru, to tell whose they are. Opening a web also sends its domain to crt.sh and Cert Spotter, for its subdomains, and tries the ports of its server. `-offline` turns all of this off. The rest, only when you ask. The map is on `127.0.0.1` with a key, and the saved one holds names and places, never code, values or addresses. As a skill, the model is the one of your chat; on its own, one that runs on your computer, if there is one.
Reading a repository by its address asks for it to the server that keeps it. Pressing an API downloads its public documentation (APIs.guru and the file of the company, usually on GitHub): a name that is not in that directory is not sent. Pressing an MCP server sends the name of its package to npm or PyPI. Claude Code reads what the program prints, as it does with your code.

## Building it

With Go 1.25 or later, `go build ./cmd/hierax` is enough. Go downloads the only package it uses, [gotreesitter](https://github.com/rubenconf/gotreesitter), which reads the syntax of sixteen languages without needing C.
`bash release.sh` packs the skill for each system.

To change it, begin with [how it is organized](docs/ARCHITECTURE.md) and [how to contribute](CONTRIBUTING.md).

## License

[Apache 2.0](LICENSE): anyone can use it, change it and send changes back. The name of the project is not part of what it gives.
