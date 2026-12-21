# Contributing

Corgi has one job: short links for one owner. The code should stay small enough to read in one sitting, so a change that removes lines is as welcome as one that fixes a bug. For a new feature, open an issue first.

1. Fork, and create a branch from `main`.
2. Run it with `BASE_URL=http://localhost:8080 DATA_FILE=links.json AUTH=off go run .` and open `http://localhost:8081`.
3. Add a test for behavior you change, and run `go test -race ./...` and `golangci-lint run`.
4. Write commits as [Conventional Commits](https://www.conventionalcommits.org).

`main` takes changes through pull requests with green checks and signed commits. Everyone follows the [Code of Conduct](CODE_OF_CONDUCT.md). Report vulnerabilities as described in [SECURITY.md](SECURITY.md).
