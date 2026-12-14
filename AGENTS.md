# AGENTS.md

There is no CI on pull requests. Before merging a PR, run both test suites yourself and confirm they pass:

```
go vet ./... && go test ./...
cd e2e && go test -count=1 .
```

The second needs Chrome installed. State in the PR that both were run and passed.
