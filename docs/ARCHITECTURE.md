# How it is organized

A project goes through four steps:

```
folder, repository or web  →  reading  →  facts  →  drawing  →  page and chat
```

`cmd/hierax` understands the command and starts the panel, or sends the order to the one already open.

## Reading

| Package | What it does |
|---|---|
| `code` | Walks the folder, joins what the others read and follows PHP |
| `scripts` | Follows JavaScript, TypeScript and Python, from the request to the table |
| `tree` | The syntax tree of a file in Java, Kotlin, C#, Go, Rust, Swift, Dart, Ruby, Scala, Elixir, Groovy, Clojure, F#, Perl, Lua or Erlang, with gotreesitter |
| `outline` | Follows those languages, from their trees. From Ruby to Erlang, `plain.go` has one reader for all: a row for each language says how it writes types, functions and calls. It gives who calls whom. `rails.go` and `phoenix.go` add the addresses and tables of Rails and Phoenix, over what `declared.go` takes from the tree, and `stranger.go` decides whom a filter stops by its branches, not by its name. The others have no addresses nor tables |
| `calls` | Follows the calls of C++ |
| `schema` | The tables, and what each request takes and gives back |
| `rules` | The access rules of Supabase and Firebase |
| `docs` | The public documentation of an API or of an MCP package, compared with what the project uses |
| `yaml` | A small reader of YAML, for Docker Compose, Kubernetes and OpenAPI |
| `mcp` | The MCP servers written in the settings of the project |
| `pick` | The window of the system to choose a folder |
| `containers` | Docker Compose: networks, volumes, ports, Traefik and the addresses that Docker gives now. The files of Kubernetes are turned into the same shape as the ones of Compose, so the rest is shared |
| `network` | Which ports it opens, who it talks to and which keys are given away |
| `structure` | The layers and how they depend on each other |
| `web` | A running web, seen from outside |
| `repo` | Downloads a repository by its address, without writing its files |

## Drawing

| Package | What it does |
|---|---|
| `drawing` | Turns the facts into the pieces and lines of each view, and into text |
| `report` | The list of addresses and problems |
| `saved` | Keeps between uses the place of each piece, what the chat reviewed and noted, and a checksum of each file |
| `panel` | The local server and, in `page/`, the page. Its side panel only has the known CVEs, who is behind each name and the ports: the rest is told by the chat |

## Only when asked

| Package | What it does |
|---|---|
| `advisories` | The known CVEs of the packages, from osv.dev |
| `hosting` | Who is behind a name, its subdomains and its open ports |
| `forms` | How a project declares its requests, learnt from one example that the chat gives and looked for in all its code |
| `interpret` | The parts that the program does not understand, for a model to read. Each answer is checked against the code |
| `webserver` | The rules of Apache, nginx, Caddy and IIS: what they close, what they ask for and where they send each address |
| `llm` | Talks to the model |

## Shared

| Package | What it does |
|---|---|
| `folders` | Which folders are not read |
| `once` | Reads each file a single time |
| `secret` | Recognizes and hides keys |

## The page

Plain scripts, without a build. `base.js` has the shared helpers, `views.js` changes from one view to another, and each view has its own file. `layout.js` places the pieces, `scene.js` draws them and `brush.js` paints them. `app.js` starts it all.
