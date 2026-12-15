# Security deployment

[Documentation map](index.md) · [Repository README](../README.md)
[Next: Adoption guides](adoption.md)

## Trusted proxies

List only direct proxy address ranges you operate. Ensure each trusted proxy
removes client-supplied forwarding fields before appending its own. Choose
either RFC 7239 `Forwarded` or the explicitly configured `X-Forwarded-*` mode.
Malformed or oversized fields fail closed to direct connection data. Trusted
prefix lists are validated, canonicalized, and capped at 256 entries. Never use
effective host or scheme without an allowlist when building redirects.
RFC 7239 elements reject duplicate parameters and invalid parameter names.

## CORS

List exact origins whenever credentials are enabled. Wildcard method, header,
exposure, and origin configurations are rejected with credentials. CORS only
controls browser response visibility; it is not authentication, authorization,
or CSRF protection. Requested methods are validated as tokens before wildcard
matching or response-header reflection. An OPTIONS request is classified as a
preflight only when `Access-Control-Request-Method` is present. Once classified,
every present preflight control field is validated even when its first value is
empty. Malformed preflight origins never reach the application handler; malformed
or denied ordinary origins still reach downstream without this layer adding
allow fields. CORS is not a request-execution authorization gate.

## CSRF

`csrf.New` wraps Go's `http.CrossOriginProtection` and follows the
[OWASP CSRF Prevention Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html#fetch-metadata-headers)
Fetch Metadata policy:

- `GET`, `HEAD` and `OPTIONS` always pass. OWASP requires that safe methods
  never change state; review any handler that does, because this layer cannot
  protect it.
- When `Sec-Fetch-Site` is present it decides: `same-origin` and `none` (a
  user-driven navigation) pass, and `same-site` and `cross-site` are rejected,
  so sibling subdomains are not trusted unless listed in `TrustedOrigins`.
- Without `Sec-Fetch-Site`, the mandatory fallback compares the `Origin` host
  with the request `Host`. A mismatch, including `Origin: null`, is rejected.
- A request with neither header is treated as a non-browser request and
  passes. This is the fail-open choice OWASP allows for absent headers. Browsers
  have sent `Sec-Fetch-Site` on every request since 2023, so a browser-borne
  forgery always carries at least one of the two fields. Endpoints that must
  also block clients without these fields need their own authentication.
- Because the fallback trusts `Host`, run `trustedhost` first. Behind a proxy
  that rewrites `Host`, list the public origin in `TrustedOrigins`, which OWASP
  prefers to deriving the target origin from request data.
- Fetch Metadata is only sent to potentially trustworthy URLs. Serve the whole
  application over HTTPS with HSTS, as OWASP requires.
- `TrustedOrigins` must already be in the serialization browsers send, because
  the comparison is byte for byte; any other spelling is a constructor error.
- `BypassPatterns` are for intentional cross-origin endpoints such as webhooks
  and CORS APIs. Each must authenticate its callers by other means. Only direct
  `ServeMux` pattern matches bypass; cleaned or redirected paths do not.

This layer does not replace `SameSite` cookies, which remain useful defense in
depth, and does not address login CSRF before a session exists.

## Trusted hosts

`trustedhost.New` rejects a missing or unlisted `Host` with `421 Misdirected
Request` before any inner layer runs. List every public host name, with a port
only when one must be pinned; `*.example.com` admits subdomains but not
`example.com` itself. It reads only `Host` and never forwarding headers, so
place it where `Host` is the value your application trusts.

## HSTS and headers

HSTS requires `AcknowledgeHSTS`. Confirm HTTPS works for every covered host
before enabling a long max age or subdomains. CSP is opt-in because this package
cannot infer scripts, templates, nonces, or application assets.

## Compression

Set `Cache-Control: no-transform` for secrets reflected near attacker-controlled
input. Compression skips ranges, existing encodings, no-body statuses, HEAD,
and small responses. The opt-out is honored across every Cache-Control field
line. Eligible large responses continue as bounded-memory gzip streams. Coding
changes remove representation-specific length, digest, and entity-tag fields.

## IDs, bodies, and timeouts

Inbound IDs are untrusted by default, accept printable ASCII only, and are
never authorization evidence. Body limits apply to encoded transport bytes
before decoding and must be installed before any reader consumes the body.
They can only count unread bytes visible at installation. Context deadlines do
not interrupt code that ignores context.
Buffered handler timeouts cap retained output and intentionally reject
streaming capabilities. `MaxConcurrent` also bounds handler executions that
remain after their timeout because they ignored cancellation.

Content negotiation rejects duplicate or oversized `Content-Type` fields before
parsing and validates all `Accept` field values before allowing a
representation. A valid leading range cannot hide a malformed or oversized
tail.
