# Contributing

Go implementation of Clojure. See `AGENTS.md` for the fuller architecture map (reader,
compiler, runtime) if you're touching the language core rather than the CLI/build tooling.

## Running the gate

Quick check (verified clean before writing this down):

```bash
go build ./...
go vet ./...
gofmt -l pkg cmd conformance templates    # must print nothing
```

Full gate (from `AGENTS.md` — long-running, has its own timeout for a reason):

```bash
CGO_ENABLED=0 go build ./... && go vet ./... \
  && gofmt -l pkg cmd conformance templates \
  && go test ./... -timeout 1800s -p 1
```

`AGENTS.md` is explicit that `go test ./...` output must be read in full, not piped
through `head`/`grep` — a filtered pass/fail summary "proves nothing" about which
packages actually ran. Same expectation applies to a human running it for a PR.

## What a good PR looks like

- **JVM-compatible semantics matter more than idiomatic Go.** If a change makes the Go
  code cleaner but changes observable Clojure behavior (numeric tower results, hashing,
  reader syntax), that's a compatibility regression, not a refactor — the numbered ADRs
  referenced throughout `AGENTS.md`/README exist because these decisions were made
  deliberately once already.
- **New language features start as an issue, not a PR**, if they change surface behavior
  — the project has a large, deliberate scope (see the M0–M2 status table in the README)
  and a feature landing without discussion risks being reverted for a reason a PR
  description didn't anticipate.
- **AOT (`cljgo build`) and interpreted paths both need checking** if your change touches
  anything that runs both ways — a fix that only shows up under one execution mode is an
  incomplete fix.

## Filing an issue

Include the exact `.clj` snippet that reproduces the problem, which execution mode(s) you
saw it under (repl, `cljgo run`, `cljgo build`), and — if it's a compatibility question —
what a real JVM Clojure REPL does with the same input. That last one turns "this seems
wrong" into something fixable in one pass.
