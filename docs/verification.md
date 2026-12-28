# Verification evidence

[Documentation map](index.md) · [Repository README](../README.md)
[Next: API reference](api.md)

Run `scripts/check.sh` from the repository root. It runs `go vet`, the tests
with race detection, the glippy lint in `.glippy.toml`, govulncheck and gosec,
with tool versions pinned in `tools/go.mod`. CI runs the same script, the
conformance script, the sibling harness against its pinned releases and a fuzz
smoke for every fuzz target, scans for secrets with gitleaks and checks pull
requests for incompatible API changes. See
[contributor verification](../CONTRIBUTING.md#verification).
No test requires a running database, proxy, cache, exporter, or other
production service.

| Evidence | Blocking command and acceptance |
|---|---|
| behavior and HTTP integration | `scripts/check.sh test` and `scripts/check-conformance.sh`; all pass |
| sibling interoperability | sibling harness with `GOWORK=off`; pinned router and service contracts pass |
| race safety | race-enabled tests; no race report |
| fuzz smoke | every fuzz target completes 10000 executions without failure |
| leaks | tests include the middleware leak contract; no middleware-owned goroutine |
| standards policies | tests and conformance script; proxy, CORS, content, compression, and headers pass |
| response capabilities | real HTTP/1.1 and HTTP/2 plus nested interface matrix pass |
| privacy | observation tests exclude payload data and bound all labels |
| dependencies | govulncheck and dependency review pass |
| static quality | vet, glippy, gosec and the API compatibility check pass |

Fuzzing covers descriptor names, request IDs, request body limits, split
response writes, forwarding fields, CORS origins and preflights, media
negotiation, content coding, configured security headers and observation
bounds.

Benchmarks cover empty and deep chains, request IDs, proxy parsing, CORS
preflights, compression, and contended admission. Results are machine-specific;
the release record must preserve Go version, OS, architecture, CPU, payload,
concurrency, and benchmark duration with any regression claim.

## Historical local release run

On 2026-07-18, the former shared verification passed with Go 1.26.5 on Darwin arm64,
Apple M4 Max. It reported 100.0% production statement coverage, 59/59 killed
mutants, eight two-second fuzz targets, no race, leak, vulnerability, lint,
Staticcheck, API, documentation, architecture, or NilAway finding, and green
real HTTP plus pinned sibling integration suites.

This retained snapshot is machine-specific historical evidence, not the
current repository verification status.

| Benchmark | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| empty chain | 389.8 | 1,056 | 11 |
| 128-layer chain | 383.2 | 1,056 | 11 |
| request ID | 577.4 | 1,521 | 18 |
| trusted proxy parse | 989.5 | 1,945 | 18 |
| CORS preflight | 1,854 | 1,968 | 36 |
| gzip response | 42,645 | 817,428 | 58 |
| contended admission | 536.8 | 1,062 | 11 |

These 100 ms benchmark samples are evidence for this machine, not portable
service-level objectives. The enforced observation ceiling is separately
machine-independent.
