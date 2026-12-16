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
  passes. This is net/http's default, not OWASP's recommendation: OWASP
  suggests blocking requests without Fetch Metadata on sensitive endpoints.
  Current browsers send `Sec-Fetch-Site` to potentially trustworthy URLs
  (HTTPS and localhost), and send `Origin` on every cross-origin unsafe
  request, so a browser-borne forgery against such a URL carries at least one
  of the two fields. Endpoints that must also block clients without either
  field need their own authentication.
- Because the fallback trusts `Host`, run `trustedhost` first. Behind a proxy
  that rewrites `Host`, list the public origin in `TrustedOrigins`, which OWASP
  prefers to deriving the target origin from request data.
- Fetch Metadata is only sent to potentially trustworthy URLs. Serve the whole
  application over HTTPS with HSTS, as OWASP requires.
- `TrustedOrigins` entries and the received `Origin` are both reduced to the
  serialization browsers send, with the same rules `cors` uses, before they
  are compared. Case, default ports and IP-literal spelling therefore do not
  matter. IPv4 labels with a leading zero, which browsers read as octal, and
  zero-padded ports such as `:08443`, which browsers never send, are a
  constructor error, and so are `null` and `*`: a trusted `null` would admit
  any sandboxed page.
- `BypassPatterns` are only for endpoints that accept no ambient credentials
  (cookies, HTTP authentication or client certificates) and authenticate each
  caller explicitly, such as signed webhooks. A cross-origin API that browsers
  call with credentials must list its callers in `TrustedOrigins` instead.
  Only direct `ServeMux` pattern matches bypass; cleaned or redirected paths
  do not. A pattern ending in `/` bypasses its whole subtree and a pattern
  without a method bypasses every method, so `/` or `POST /` turns protection
  off for the whole site.

`SameSite` cookies remain useful defense in depth beside this layer.

## Trusted hosts

`trustedhost.New` answers a missing or malformed `Host` with `400 Bad Request`
and a well-formed but unlisted one with `421 Misdirected Request`, before any
inner layer runs. Every label must be letters, digits and hyphens, so nothing
unchecked can precede a wildcard suffix. List every public host name, with a
port only when one must be pinned; `*.example.com` admits subdomains but not
`example.com` itself.

It checks `r.Host` only. A host derived from forwarding headers, such as
`X-Forwarded-Host` read through `proxy.FromContext`, is not checked and must be
validated against its own allowlist before it is used.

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
