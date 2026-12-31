# Changelog

This project follows Semantic Versioning and Keep a Changelog.

## Unreleased

## 2.6.0 - 2026-12-31

### Added

- Use `deadline.NewRequest` for synchronous handlers when the application
  sets its own timeout limit. It accepts any positive duration. `deadline.New`
  and `deadline.NewTimeout` still reject timeouts over 24 hours.

## 2.5.0 - 2026-12-28

### Added

- Capture a handler's response with `responselimit.New` before sending it.
  The caller chooses the byte limit and the reply to send if a write
  exceeds it. This adds no deadline or background worker.

## 2.4.0 - 2026-12-22

### Changed

- Run CI with this repository's own `scripts/check.sh` and standard tools
  pinned in `tools/go.mod`: `go vet`, race-enabled tests, glippy, govulncheck,
  gosec, gitleaks and apidiff, plus the conformance check, the sibling
  harness against its pinned releases and a fuzz smoke. The repository no
  longer depends on go-library-tools; `.golib.yaml`, `modules.json`,
  `packages.json`, the Makefiles, the cspell setup, the go-doc API baseline
  and the `.verification` evidence are removed.

### Fixed

- `cors` and `csrf` serialize a configured or received origin port as its
  decimal value, as a browser does. A configured origin with a leading-zero
  port, such as `https://partner.example:08443`, now matches the
  `https://partner.example:8443` a browser sends. Before, `cors` kept the
  entry as written, so it never matched and the origin was denied without a
  configuration error, and `csrf.New` returned `ErrInvalidPolicy` for it.
  This only admits origins that a policy already lists, and widens what
  `csrf.New` accepts, so it ships in a minor release.

## 2.3.0 - 2026-12-16

### Changed

- `csrf` and `cors` now share one origin serializer. `csrf.New` accepts
  trusted origins in any spelling a browser would normalize, such as
  `HTTPS://Partner.example`, `https://partner.example:443`, `http://127.1`
  or `http://[2001:0db8:0::1]`, where it returned `ErrInvalidPolicy` before,
  and matches the received `Origin` after the same normalization instead of
  byte for byte, so `csrf` and `cors` classify http and https origins the
  same way. Leading-zero IPv4 labels and ports, `null` and `*` remain invalid
  trusted origins, while `cors` still accepts `null` and `*`. This widens
  what `csrf.New` accepts, so it ships in a minor release. `cors` behavior is
  unchanged.

### Security

- A request that `http.CrossOriginProtection` rejects now passes `csrf` as
  a trusted origin only when it carries exactly one `Origin` field that
  parses and serializes to a trusted origin. A request with several
  `Origin` fields is no longer trusted on its first value.

## 2.2.0 - 2026-12-15

### Added

- `csrf` rejects cross-origin state-changing browser requests by wrapping
  `http.CrossOriginProtection`, with validated trusted origins and bypass
  patterns, following the OWASP Fetch Metadata guidance. It needs no tokens
  or session state.
- `trustedhost` rejects requests whose `Host` is missing or malformed with
  `400 Bad Request`, and a well-formed `Host` not on an explicit allowlist
  with `421 Misdirected Request`. It checks `r.Host` only.

### Fixed

- CORS now matches configured IP-literal origins written in a non-canonical
  form. IPv6 hosts are re-serialized as compressed lowercase hex without
  embedded IPv4, and IPv4 shorthand, hexadecimal and octal hosts as dotted
  decimal, so `http://[2001:0db8:0::1]` and `http://127.1` admit the
  `http://[2001:db8::1]` and `http://127.0.0.1` origins browsers send.

### Changed

- `cors.New` now returns `ErrInvalidPolicy` for configured origins that a
  browser cannot send or would read differently: a host whose last label is
  numeric but that is not a valid IPv4 address (`http://256.0.0.1`,
  `http://1.2.3.4.5`, `http://example.123`), and IPv4 labels with a leading
  zero, which browsers read as octal (`http://192.168.001.010` is
  192.168.1.8). Upgrade note: such entries previously compiled but never
  matched a browser origin; write them in dotted decimal or remove them.

## 2.1.1 - 2026-12-05

### Fixed

- Observation no longer cuts a route or client class inside a UTF-8
  character: truncation moves back to the character's first byte, so
  observers receive valid UTF-8. Bytes that are already invalid are still
  cut by bytes.

### Changed

- Clarify middleware ordering, borrowed callback/request ownership, cancellation,
  writer capabilities and limit scope. Document existing chain-depth, negotiation,
  buffered-timeout and observation limitations without changing runtime policy or
  endorsing them as protocol conformance.

## 2.1.0 - 2026-10-22

### Changed

- Publish the current source and documentation with a fresh immutable tag.
- Build with Go 1.27.3 to address GO-2026-6809 in `crypto/x509`.
  Consumers should use Go 1.27.3 or newer.

## [2.0.1] - 2026-10-11

### Changed

- Refresh test-only Testify to v1.12.1 and adopt Authorization v1.1.0
  through its canonical HTTP adapter in the internal sibling harness.
  Preserve authenticated identity and fail-closed authorization, including
  mapping errors, invalid decisions, and configured rejection handlers.

- Adopt Correlation v1.1.2 and its canonical HTTP adapter in the internal
  sibling harness, preserving request identity and explicit peer trust.

### Fixed

- Preserve CORS origin identity when Unicode normalization encounters
  supplementary characters or intervening starters by updating the IDNA
  dependency graph. Add public allowlist and dynamic-policy regressions.

## [2.0.0] - 2026-09-27

### Breaking

- Require Go 1.27.0 and migrate the root module and all public package imports
  to `github.com/faustbrian/go-http-middleware/v2`. The source remains at the
  repository root on main; v1 consumers retain their published dependency.
- Malformed CORS preflights now fail closed before application routing, and
  oversized Content-Type fields are rejected before parsing. Applications
  must not rely on malformed envelopes reaching their handlers.

### Fixed

- Reject malformed CORS preflight envelopes before application routing,
  including duplicate or invalid origins and present-but-invalid method or
  requested-header fields.
- Apply the configured content-negotiation byte ceiling to request
  `Content-Type` values before parsing.
- Honor `Cache-Control: no-transform` across every response field line before
  enabling gzip compression.
- Capture recovery stacks directly into the configured bounded buffer instead
  of allocating an unbounded intermediate trace.

### Changed

- Publish the machine-auditable [specification decision register](docs/specification-decisions.md)
  with authority monitoring, conformance bindings, and durable decision
  history for the HTTP middleware policy surface.

Current specification decision content:

- HTTPMIDDLEWARE-DEC-001 sha256:ac7f1a971688a278debc11526319e41b5a9fde65029e5b8116af94031774f7cf
- HTTPMIDDLEWARE-DEC-002 sha256:32f235a5b6904cc389028f57d64710f05dd8d16bef4682b801dfa9df18801c98
- HTTPMIDDLEWARE-DEC-003 sha256:5ca1bec6225929c7a25aff601ed17148960bac465df08c83a1364caaeb77abf1
- HTTPMIDDLEWARE-DEC-004 sha256:1061435c5c0169974df8f7a816a4e93816e09430c71c96d9bb4069917ece6907
- HTTPMIDDLEWARE-DEC-005 sha256:116bfc4a2fd0cf94a9a51251a6b86e4270629e82489a6a886369489e9664bb91
- HTTPMIDDLEWARE-DEC-006 sha256:b9e73bafaf90c1f517c1f45473f4eac1ec3f622633078ed3714622b07c4fd6ec
- HTTPMIDDLEWARE-DEC-007 sha256:5d0330131bfae527456e203b65aadbd9559545b85e5b14cf43160ddaab7ccee8
- HTTPMIDDLEWARE-DEC-008 sha256:42307e67ed4072251057a97cfd61d7d453fb163bfdf6a7788be9ca38e3d0768b
- HTTPMIDDLEWARE-DEC-009 sha256:e66a0435f1e69599c8c58147fe405093e506a8570f9f6f4475d0b996ac89415d
- HTTPMIDDLEWARE-DEC-010 sha256:e6c3cb35526dd48a121e5180f3e2a30d67adb5bcae9e0e6861de2aeb5fa2d786
- HTTPMIDDLEWARE-DEC-011 sha256:0450178874719bd880e705596c8f2bfcc64cc8a725cdc8098592d31ad9be93e9
- HTTPMIDDLEWARE-DEC-012 sha256:477e63e3c48ef6087dfb88d593bb0be02be5cc556940f8edf9b2e3c76082098c
- HTTPMIDDLEWARE-DEC-013 sha256:c56c51381ab6f0bb613c2a31f3e0bb00ee0bceeaf4c7944a5a014ac3e1084da3
- HTTPMIDDLEWARE-DEC-014 sha256:5b857207fd48f586341935eebc2aeac2c8c7e930f280df330d72d4f83d3a5717
- HTTPMIDDLEWARE-DEC-015 sha256:100f655f802a18504974028f22573999f0e4157485641054fe456f4c0ed9d4d7

- Adopt the checksum-verified `go-library-tools` v1.2.0 CLI and immutable
  shared workflow so local and hosted gates enforce specification governance
  while preserving the API baseline, mutation checkpoints, HTTP conformance
  tests, sibling integration harness, and package fixtures.
- Adopt the checksum-verified `go-library-tools` v1.3.0 CLI, schema-v2 cohesion
  metadata, repository-local validation target, and immutable shared workflow.
- Adopt the checksum-verified `go-library-tools` v1.4.0 CLI and immutable
  shared workflow so authority monitoring uses the stabilized request profile
  and public-first module resolution.
- Reconcile the sibling integration harness with the immutable public SumDB
  identities for its Golib v1.0.0 dependencies.

### Documentation

- Complete the documentation and support entry points, bind example metadata
  to compiler-checked examples, and activate direct discussion and private
  vulnerability-reporting routes.
- Document the non-releasable sibling interoperability harness and distinguish
  its historical verification snapshot from current repository status.
- Add immutable v1.4.0 ecosystem and service-edge family navigation.
- Record the behavior-neutral reviews of Go 1.26.7 through 1.26.8, RFC 9110
  Erratum 9162, current WHATWG Fetch and URL sources, and W3C Referrer Policy;
  the selected middleware behavior and conformance bindings remain unchanged.

- Remove completed implementation plans from the release tree and retain
  package-owned documentation as the maintained reference.
- Link the public module to the versioned Golib ecosystem design language and
  package-selection guidance.

## 1.0.0 - 2026-08-25

### Changed

- Exclude intentional nested modules from root local-proxy archives so local,
  bootstrap, CI, and public module checksums describe the same source
  boundary.

- Track the pinned documentation-tool lockfile so clean CI checkouts install
  the exact validated cspell dependency.

- Reconcile standalone dependency checksums against deterministic current
  module archives so CI, local verification, and release consumers resolve
  identical content.

- Harden standalone documentation validation with deterministic spelling and
  link checks, package-specific documentation gates, and repository-local
  contributor guidance.

### Documentation

- Replace obsolete standalone-repository links and workflow claims with
  monorepo-canonical targets and current release guidance.

### Added

- Explicit immutable middleware chains and named order descriptors.
- Bounded request ID, recovery, body limit, deadline, trusted proxy, CORS,
  security header, compression, observation, content, admission, and response
  policy packages.
- HTTP/1.1 and HTTP/2 integration fixtures, fuzzing, mutation checks,
  benchmarks, ownership adapters, and release automation.
- A bounded request-scoped route recorder for routers that clone requests.
- A pinned specification decision register and focused conformance gate for
  HTTP, Fetch, URL, forwarding, HSTS, and Go runtime behavior.

### Changed

- Publish the module from its standalone `github.com/faustbrian/go-http-middleware` identity while preserving its documented API and behavior.
- Link the conformance source matrix directly to the canonical specification
  decision register.
- Regenerated the exported API baseline with the pinned Go documentation
  formatter without changing the public contract.
- Bound trusted-prefix and configured media-policy collections, handler
  deadlines, admission waits, and observation method/protocol cardinality.
- Bound context-ignoring buffered-timeout executions with an explicit
  per-middleware concurrency limit.
- Compare CORS preflight methods with HTTP's case-sensitive method semantics.

### Fixed

- Prove that requests admitted from free capacity bypass the bounded waiter
  queue instead of inheriting its configured delay.
- Give the real-listener informational-timeout assertion enough scheduling
  budget to remain deterministic under parallel CI load.
- Make admission waiter-bound verification deterministic under heavily
  parallel coverage execution.
- Preserve acceptable gzip coding after buffer spill and close streaming
  encoders during panic unwind.
- Reject control characters in identifiers, malformed media wildcards and
  parameters, and canceled requests before admission.
- Reject nil conditional results and ordering constraints placed between
  duplicated target layers.
- Preserve informational responses through buffered timeout, commit protocol
  switches through compression, and reject invalid status codes.
- Reject malformed wildcard CORS methods, invalid origin ports, duplicate
  Forwarded parameters, and non-ASCII identifiers.
- Extract route and client-class metadata after downstream completion and
  contain metadata-extractor panics.
- Reject duplicate content types and malformed or oversized Accept tails even
  when an earlier media range matches.
- Preserve response trailers through compression while removing stale digest,
  length, and entity-tag metadata for the identity representation.
- Preserve implicit identity encoding preference and accept bounded Unicode
  origins whose IDNA serialization is valid.
