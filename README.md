# xp-mcp-server

A local MCP server that keeps the structure of XP work in progress (iterations, stories, reviews
and technical debts) in a per-project database, so that an assistant reads and updates one
backlog item at a time.

## Checking the code

With Go and [mise](https://mise.jdx.dev) installed:

```sh
mise run check
```

It runs `go vet`, the linter and the tests. The linter also fails on a file that is not formatted,
without rewriting it. Its version is pinned in `mise.toml`, and mise installs it on the first run.
