# Contributing

## Before Editing

1. Read [`AGENTS.md`](AGENTS.md) and the affected module's docs.
2. Run standalone Go tests in the affected module.
3. Identify dependants among this repository's modules (`.`, `integration/siblings`).
4. Preserve unrelated work and generated/corpus provenance.

## Changes

Keep commits focused and conventional. Update every affected changelog with
the behavior and migration impact. Public API changes require compatibility
evidence and documentation. Specification behavior requires a decision record,
fixture coverage, and interoperability evidence.

New direct dependencies and dependency updates must follow the
[dependency governance policy](AGENTS.md#dependencies-and-supply-chain). Package-local
update bots are forbidden; the root policy owns every module and action update.

Specification-backed changes must follow the
[specification governance contract](AGENTS.md#design), update
the affected stable
[decision entries](docs/specification-decisions.md), and complete the
Specification Decisions
section of the pull request template. An unresolved interpretation or stale
source pin is release-blocking; peer behavior cannot silently select policy.

Mutation testing is optional and local, not a required PR status.

Do not add machine-specific paths, bypass flags, or aggregate quality metrics
that hide a failing package.

## Verification

Use Go 1.27.2 for development and CI; module minima remain Go 1.27.0. Root
tests need no sibling checkout or ecosystem ledger:

```bash
GOWORK=off go test ./...
```

Ordinary tests run deterministic fuzz seeds and saved corpus regressions, not
active exploration. The owned `integration/siblings` module is a separate public
dependency interoperability harness, not a requirement to clone sibling repos.
Neither module declares services or test/build tags; real HTTP tests create
their own disposable listeners.

`scripts/check.sh` runs the same checks as CI: `go vet`, `go test -race` (the
root module; `integration/siblings` runs without `-race`), the glippy lint
configured in `.glippy.toml`, govulncheck and gosec, for both modules. In
`scripts/check.sh` the harness builds against the root module at the same
commit. Tool versions are pinned in `tools/go.mod`, so the Go toolchain is the
only prerequisite. Run one step with `scripts/check.sh test` (or `vet`, `lint`,
`vuln`, `gosec`). `API_BASE=<commit> scripts/check.sh api` fails on
incompatible API changes in the root module since that commit; CI runs it
against the pull request's base.

CI also runs `scripts/check-conformance.sh`, the sibling harness against its
pinned releases with `GOWORK=off`, and a 10000-execution fuzz smoke for each
fuzz target. Request/body/header limits, deadline and compression cleanup,
response interface preservation, proxy trust, CORS and observation privacy
changes retain their affected boundary and real-HTTP assertions.

Select one target for longer active exploration:

```bash
GOMAXPROCS=2 GOWORK=off go test -run '^$' -fuzz '^FuzzBodyLimit$' -fuzztime=2s -parallel=1 -timeout=2m ./bodylimit
```

For a relevant public-consumer change, run the owned harness against its
pinned releases:

```bash
(cd integration/siblings && GOWORK=off go test ./... -count=1)
```

Preserve root and harness API/dependency contracts and the
[release preconditions](docs/release.md). Report unavailable, skipped and
failed boundaries honestly.

glippy accepts the existing findings recorded in each module's
`.glippy-baseline.json`; new findings fail. Fix a finding, or suppress it
inline with `//glippy:ignore <rule> <reason>`. Regenerate a module's baseline
after fixing findings from its directory with:

```bash
GOWORK=off go tool -modfile="$(git rev-parse --show-toplevel)/tools/go.mod" glippy lint --config="$(git rev-parse --show-toplevel)/.glippy.toml" --generate-baseline=.glippy-baseline.json ./...
```

Secret scanning runs gitleaks with `.gitleaks.toml`. Reviewed false positives
go in `.gitleaksignore` as exact finding fingerprints.

## Adding A Module

Follow [repository structure policy](AGENTS.md#repository-structure). New modules
require an explicit purpose, ownership boundary, dependency review, full
quality gates, documentation, changelog, license, security policy and
compatibility plan.
