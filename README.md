# Hierax

**See what a stranger can do in your app.**

A skill for Claude Code that draws your project as a map (screens, API, tables, containers, ports) and marks what someone without an account can reach.

![Hierax on an example bookshop: the system, the inside of its API, what a stranger reaches, the tables and the known CVEs](docs/pictures/hierax.gif)

## Install

**With Node.js**

```bash
npx skills add rubenconf/Hierax -g -a claude-code
```

The first time, and when there is a new version (`npx skills update hierax -g`), it asks before downloading the program for your computer. The program and your maps are in `~/.hierax`.

**Mac and Linux**, without Node.js

```bash
mkdir -p ~/.claude/skills && curl -fsSL "https://github.com/rubenconf/Hierax/releases/latest/download/hierax-$(uname -s | tr A-Z a-z)-$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/').tar.gz" | tar -xz -C ~/.claude/skills
```

**Windows** (PowerShell), without Node.js

```powershell
mkdir -Force "$HOME\.claude\skills" | Out-Null; curl.exe -fsSL -o "$env:TEMP\hierax.tar.gz" https://github.com/rubenconf/Hierax/releases/latest/download/hierax-windows-amd64.tar.gz; & "$env:SystemRoot\System32\tar.exe" -xzf "$env:TEMP\hierax.tar.gz" -C "$HOME\.claude\skills"
```

Restart Claude Code if it was open. The last two also update it: run them again.

## Use

In Claude Code, inside your project:

| | |
|---|---|
| `/hierax` | Opens the map of this project |
| `/hierax what can a stranger do?` | Any question: the chat answers and the map points at it |
| `/hierax https://github.com/owner/name` | A repository, without cloning it |
| `/hierax https://example.com` | A running web, seen from outside |
| `/hierax stealth example.com` | The same with few requests |

![Containers, networks, ports and outside services](docs/pictures/system.png)

It also shows the [API, the tables, the known CVEs and the subdomains](docs/DETAILS.md#what-it-shows), in [many languages and frameworks](docs/DETAILS.md#what-it-reads).

## Before using it

- Opening a web tries usual addresses and every port of its server. Use it only on what is yours, or with permission.
- It never says that an application is secure, and "no check was found" [can be wrong](docs/DETAILS.md#what-it-does-not-do).
- The program does not send your code anywhere. Names of packages and servers are looked up on the internet, and `-offline` turns it off. Claude Code reads what it prints. [What leaves your computer](docs/DETAILS.md#what-leaves-your-computer).

## More

It also works without Claude Code: `hierax <folder, repository or web>`. To build it, `go build ./cmd/hierax` with Go 1.25 or later.
[Details](docs/DETAILS.md) · [How it is organized](docs/ARCHITECTURE.md) · [Contributing](CONTRIBUTING.md) · [Apache 2.0](LICENSE)
