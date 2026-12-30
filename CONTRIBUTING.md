# Contributing to `pixknit`

1. Keep `go.mod` strictly Go 1.22+ standard library with zero external dependencies.
2. Run formatting, vet, race tests, and smoke tests locally before opening a PR:
   ```bash
   gofmt -l .
   go vet ./...
   go test -count=1 -race -cover ./...
   ./scripts/smoke.sh
   ```
