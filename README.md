# http-middleware

[![CI](https://github.com/faustbrian/go-http-middleware/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/faustbrian/go-http-middleware/actions/workflows/ci.yml)
[![Documentation](https://img.shields.io/badge/docs-adoption_and_API-blue)](docs/index.md)
[![Go Reference](https://pkg.go.dev/badge/github.com/faustbrian/go-http-middleware/v2.svg)](https://pkg.go.dev/github.com/faustbrian/go-http-middleware/v2)
[![Release](https://img.shields.io/github/v/release/faustbrian/go-http-middleware?sort=semver)](https://github.com/faustbrian/go-http-middleware/releases)
[![Go](https://img.shields.io/badge/go-1.27.0-00ADD8?logo=go)](https://go.dev/)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Explicit, bounded server-side HTTP middleware built on `net/http`. The root
package composes only the middleware supplied by the caller. There is no
registry, router, server runtime, service container, background process, or
global default chain.

## Adoption entry points

The root module is `github.com/faustbrian/go-http-middleware/v2` (stable).
It requires Go 1.27.0. Pin the published `v2.0.1` root tag
with `go get github.com/faustbrian/go-http-middleware/v2@v2.0.1`.
Install only the modules your application imports; nested module status and
migration boundaries remain documented separately.

Start with the [documentation map](docs/index.md) for package selection,
examples, operational constraints, and contributor references.

## Five-minute chain

```go
must := func(value middleware.Middleware, err error) middleware.Middleware {
    if err != nil {
        panic(err) // Fail startup on invalid transport policy.
    }
    return value
}

ids := must(requestid.New(requestid.Policy{}))
recoverPanics := must(recovery.New(recovery.Policy{}))
limitBodies := must(bodylimit.New(bodylimit.Policy{MaxBytes: 1 << 20}))
security := must(secureheader.New(secureheader.APIDefaults()))

chain, err := middleware.New(
    recoverPanics,
    ids,
    limitBodies,
    security,
)
if err != nil {
    panic(err)
}
handler, err := chain.Handler(application)
if err != nil {
    panic(err)
}
if err := http.ListenAndServe(":8080", handler); err != nil {
    panic(err)
}
```

The first middleware receives the request first. The response returns through
the list in reverse. `Handler` rejects nil terminals, invalid descriptors, and
middleware that returns nil.

## Independently importable middleware

Every subpackage returns the standard `func(http.Handler) http.Handler` shape:

```go
limit, err := bodylimit.New(bodylimit.Policy{MaxBytes: 8 << 20})
if err != nil {
    return err
}
handler := limit(uploadHandler)
```

Importing the root does not import codecs, telemetry SDKs, authentication,
authorization, rate limiting, idempotency, routing, or server lifecycle.

## Packages

| Package | Owns | Important boundary |
|---|---|---|
| root | chains, descriptors, conditions | 256-layer maximum |
| `requestid` | request/correlation IDs | inbound values untrusted by default |
| `recovery` | panic containment | never rewrites committed responses |
| `bodylimit` | encoded request byte limit | no payload decoding |
| `deadline` | context and buffered handler timeouts | no arbitrary-code interruption |
| `proxy` | effective peer/host/scheme/prefix | explicit trusted networks only |
| `trustedhost` | `Host` allowlist | no forwarding headers consulted |
| `cors` | server CORS responses and preflights | not authentication or CSRF |
| `csrf` | cross-origin unsafe-method rejection | safe methods must not change state |
| `secureheader` | explicit response headers | HSTS requires acknowledgement |
| `compress` | bounded gzip negotiation | buffered mode is not streaming |
| `observe` | bounded completion events | no raw path, query, body, or headers |
| `content` | 406/415 media guards | no encoder or decoder |
| `admission` | local in-flight bounds | not distributed rate limiting |
| `responsepolicy` | no-store and readiness admission | no response cache |
| `adapter` | ownership names and overlap checks | no sibling policy reimplementation |
| `middlewaretest` | deterministic fixtures | test-only behavior helpers |

## Recommended API order

`recovery -> trusted proxy -> request ID -> observe -> trusted host -> CORS ->
CSRF -> security headers -> admission -> deadline/body limit -> owning-package policies ->
compression -> application`

Order is application-specific. Compression must remain outside handlers whose
already-encoded responses it should observe, and recovery must surround every
layer whose panic it should contain. See [the ordering reference](docs/ordering.md).

## Security posture

Defaults deny forwarding and inbound identifier trust. All configured header
values reject controls. Parsing and retained buffers have explicit limits.
These controls complement, but do not replace, ingress validation, server
timeouts, TLS, request-header limits, authentication, authorization, CSRF
defenses, or application validation.

Read [SECURITY.md](SECURITY.md), [the threat model](docs/threat-model.md), and
[deployment guidance](docs/security.md) before production use.

Observable choices around HTTP, Fetch, Go runtime contracts, and deployment
policy are recorded in the
[specification decision register](docs/specification-decisions.md). The pinned
[conformance matrix](specification/README.md) maps those decisions to
authoritative sources and executable evidence.

Shared package selection, construction, ownership, and lifecycle expectations
follow the versioned [Golib ecosystem
index](https://github.com/faustbrian/go-library-tools/blob/v1.8.4/docs/ecosystem/README.md)
and its [service-edge package
guidance](https://github.com/faustbrian/go-library-tools/blob/v1.8.4/docs/ecosystem/design-language.md#package-families-and-selection).

## Compatibility

The minimum toolchain is Go 1.27.0. Normal tracking and header wrappers preserve
the exact `Flusher`, `Hijacker`, `Pusher`, and `ReaderFrom` set of the underlying
writer. Buffered timeout and compression intentionally do not expose streaming
interfaces. See [the complete matrix](docs/responsewriter.md).

## Documentation and support

Use the [documentation index](docs/README.md) for adoption, API, operations,
security, performance, compatibility, FAQ, and troubleshooting guidance. The
[compiler-checked examples](example_test.go) demonstrate the public chain and
request-ID APIs. Report defects through [support](SUPPORT.md), report
vulnerabilities through the private process in [SECURITY.md](SECURITY.md), and
review user-visible changes in the [changelog](CHANGELOG.md).

## Development

```sh
GOWORK=off go test ./...
```

`make check` and `make ci` use bounded local checks with the pinned public
verifier in `.golib.yaml`; `make check-full` retains explicit full assurance,
HTTP conformance and owned public-dependency interoperability. See
[contributor verification](CONTRIBUTING.md#verification) for isolated module
tests, fuzz seeds versus active exploration and optional local mutation.
The CI badge reflects the workflow's Required result; release qualification
and publication remain separate boundaries.

## License

MIT. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
