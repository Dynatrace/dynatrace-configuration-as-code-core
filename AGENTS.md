# AGENTS.md

Single source of guidance for AI coding agents and humans working in this repository. Do not add separate docs that exist only to give AI context. See also [README.md](README.md) and [CONTRIBUTING.md](CONTRIBUTING.md).

## Repository overview

Go library module (`github.com/dynatrace/dynatrace-configuration-as-code-core`) providing API clients for Dynatrace. It is shared by Monaco, the Dynatrace Terraform provider and similar configuration-as-code tools. It is **not** a general-purpose Dynatrace SDK. There are no executables.

- Go version is pinned in `go.mod`; use idioms that fit that version (`slices`, `maps`, `min`/`max`, ...).
- CI runs on GitHub Actions, `golangci-lint` and SonarQube.

## Code structure

| Path | Purpose |
|------|---------|
| `api/` | Shared API types (`api.Response`, `api.APIError`, `DecodeJSON`) |
| `api/rest/` | Extended REST client (retry, rate limiting, concurrency limits, listeners/logging) |
| `api/secret/` | Masking of secret values in JSON payloads |
| `api/auth/` | Creation of authenticated REST clients (OAuth, platform token) |
| `api/testutils/` | OAuth mock server for tests |
| `clients/` | One sub-package per Dynatrace API (`buckets`, `documents`, `segments`, `slo`, `automation`, `accounts`, `synthetic`, `extensions`, ...) |
| `clients/factory.go` | `clients.Factory()`, the recommended entry point for creating clients |
| `gen/` | Generated Account Management client and OpenAPI specs (see `gen/README.md`) |
| `tools/` | Scripts for format and license-header checks |

## Non-negotiable rules

- Keep changes minimal and follow the pattern of the nearest existing client. Do not refactor unrelated code.
- Every change must build, pass the unit tests and be lint-free.
- This library is consumed by other repos: renaming or removing exported identifiers, or changing behavior or defaults, is a breaking change. Since the library is only used by Monaco and the Terraform provider, breaking changes are acceptable and need no deprecation period. Mention them in the PR description.
- No new external dependencies without maintainer approval.
- Never commit secrets, tokens, environment URLs or customer data. This includes test fixtures.
- Do not hand-edit generated code in `gen/account_management/` without reading `gen/README.md`; regeneration needs manual follow-up steps and some customizations must be preserved.

## Go conventions

- `gofmt` formatting; tabs in Go files, LF line endings (see `.editorconfig`). Run `make format`.
- New `.go` files start with the Apache-2.0 license header (`// @license ... Copyright <current year> Dynatrace LLC ...`). Copy it from an existing file. `make lint` checks it.
- Wrap errors with context using `%w` and return early instead of nesting. Always pass `context.Context`.
- `.golangci.yaml` enables many linters (`errorlint`, `noctx`, `bodyclose`, `gosec`, `gocognit`, `godox`, ...). `godox` flags TODO/FIXME comments, so do not leave unscoped ones.
- Build and test packages (`./clients/slo/...`), not single files. A package may consist of several source files, each with its own `_test.go` (see `clients/documents`).
- Client pattern: `NewClient(*rest.Client)`, a package-level `endpointPath` constant, results as `api.Response` / `api.APIError`. Payloads are generally passed through as raw bytes; only some clients (buckets, documents, ...) interpret them. Register new clients in `clients/factory.go` and cover them in `factory_test.go`. Use `clients/slo` as a small template.
- Build request paths containing caller-supplied values (IDs, names) with `api.JoinPath`, never with `url.JoinPath`, `url.URL.JoinPath`, string concatenation or `fmt.Sprintf`. It rejects values that would not stay a single path segment (`..`, `/`, ...), which would otherwise retarget the request to another endpoint. Wrap its error in an `api.RuntimeError` and cover a `..` ID with a test for each method.
- Sensitive values (tokens, secrets) must never be logged.

## Comments and documentation

- Avoid unnecessary comments. Code should be self-explanatory through good names and structure.
- Comment only the non-obvious *why*: hidden constraints, API quirks, workarounds, or a scoped TODO.
- Never comment *what* the code does, and never add comments that restate the function name or narrate a change ("added", "now", "fixed").
- Keep comments short. Do not add rationale prose or long explanations unless asked.
- Exported identifiers get a short Go doc comment starting with the identifier's name.
- If user-facing behavior of a client changes, update the README (e.g. the API client table) in the same change.

## Testing

- Unit tests live next to the code as `*_test.go`, mostly in the external test package (`package slo_test`), with `testify` (`assert`/`require`) and `httptest`. No real network access.
- Cover success, error responses (`api.APIError`) and edge cases. Aim for >80% coverage of new code.
- Avoid flaky tests: no sleep- or timing-based assertions where avoidable.
- E2E tests use the build tag `e2e` (`go test -tags e2e ./...`). They create real objects and need credentials. Run them only with explicit approval and never against production. In CI they run nightly, on main, and on PRs labeled `run-e2e-test`.

## Workflow and commands

For anything beyond a trivial fix, write a short plan first (goal, affected packages, API impact, breaking-change assessment, test approach) and get it reviewed before implementing.

- `make compile`: build all packages and compile all tests (including `e2e`)
- `make test`: `gotestsum -race ./...`
- `make test-fast`: same with `-short`
- `make lint`: format check, license-header check, `go mod tidy`
- `make format`: `gofmt -w .`
- `make vet`: `go vet`
- `make add-license-headers`: add missing headers (not supported on Windows)
- Single package: `go test -race ./clients/slo/...`
- Run `go mod tidy` after any change to `go.mod`/`go.sum`.

## Commits and PRs

- [Conventional Commits](https://www.conventionalcommits.org/): `feat:`, `fix:`, `refactor:`, `docs:`, `test:`, `chore(deps):`, with an optional scope such as `feat(synthetic): ...`. CI enforces this.
- Keep commits small and atomic. Rebase only; no merge commits.
- Branch names: `feature/{description}` or `bugfix/{description}`. An issue reference is not required; the PR description is enough.
- Fill in `.github/PULL_REQUEST_TEMPLATE.md`.
- Humans remain fully responsible for every change.

## Boundaries

- Do not change CI workflows, `CODEOWNERS` or release configuration unless asked.
- Do not disclose internal URLs, environment IDs, ticket contents or customer data in code, commits or PRs.
