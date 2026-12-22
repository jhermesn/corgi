# Corgi

URL shortener for one owner: one Go package, one binary, one JSON file.

| File | What |
|---|---|
| `main.go` | Environment variables, the two ports, shutdown |
| `store.go` | Links in memory, validation, atomic file |
| `handlers.go` | Public redirects, admin page, token check |
| `ui/` | Admin page template, styles, copy button, logo |
| `charts/corgi` | Helm chart, released with the same version as the image |

- Fewer lines win. Before adding a dependency, an option or a file, look for a way without it.
- The public handler never changes links. Anything that does goes in the admin handler, behind `requireToken`.
- Redirects are temporary and uncached, because links expire and can be deleted.
- How to run, test and commit: [CONTRIBUTING.md](CONTRIBUTING.md).
