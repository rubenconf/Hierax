# Contributing

## Prepare it

You need Go 1.25 or later, and Edge, Chrome or Chromium for the tests of the page. The only package from outside is gotreesitter, and Go downloads it.
`tools.sh` runs the Go kept in `.tools/go`, or yours if there is none.

```bash
./tools.sh build -o dist/hierax.exe ./cmd/hierax   # without .exe on Mac and Linux
./tools.sh test ./...                              # the program
bash tests/page.sh                                 # the page
bash tests/program.sh                              # the program and the page together
```

## Rules

- Only the standard library, in Go and on the page. The one exception is gotreesitter, which reads the syntax of sixteen languages. `NOTICE` has its license.
- gotreesitter stays at the version in `go.mod`. Do not update it: propose it first, because the new code has to be reviewed.
- One package for each task, short functions and clear names. The code has no comments: if it needs one, find a better name.
- Each behavior has its test. A limit found in a real project becomes a small invented example in the tests, never a copy of its code.
- The same code always gives the same map.
- Everything shown carries its file and line. What is deduced says so.
- The page shows and the chat explains: no paragraphs on the page.
- Never say that an application is secure: say what was found and what was not looked at.
- The saved map never holds code, values, comments or addresses of machines.
- A web only gets `GET`, `HEAD` and `OPTIONS`, slowly and without data. Nothing leaves the computer unless the person asks for it.
