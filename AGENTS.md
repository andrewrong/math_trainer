# AGENTS.md

Math trainer is a learning web app: a Go server (with a pure-Go SQLite store) plus a TypeScript client in `sdk/typescript`, deployed as a docker service.

## Verify

Run from the repo root. `mise` is not available in the check sandbox, so do not rely on `mise run`.

- `go vet ./...`
- `go test ./...`
- `node scripts/check_*.js` (run each frontend check script, e.g. `for f in scripts/check_*.js; do node "$f"; done`)

## Rules

- Tests write only under `TMPDIR` and need no network.
- SQLite is pure Go (modernc.org/sqlite); no cgo.
- Keep secrets and absolute local paths out of the repo.
- Run L0 before committing.

## Owner approval

Changes to these paths need owner approval before merge:

- `.github/`
- `Dockerfile`
- `compose.yaml`
- `internal/config/`
- `internal/ai/`
- database migrations
- `config.example.yaml`
