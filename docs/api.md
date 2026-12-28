# API reference

[Documentation map](index.md) · [Repository README](../README.md)
[Next: Security deployment](security.md)

The authoritative symbol list is the Go documentation.
This page explains the contracts that types alone cannot express.

`Middleware` is `func(http.Handler) http.Handler`. `New` accepts unnamed
middleware. `Describe` adds a stable name, explicit duplicate permission, and
`Before`/`After` constraints. `Described` validates names, duplicates, order,
nil values, and the 256-layer bound. `Handler` also rejects nil terminals and
nil results.

Constructors return typed configuration errors supporting `errors.Is` and
`errors.As`. Runtime handlers cannot return Go errors, so short circuits use
HTTP responses and injected observers. Policies are copied during construction;
function fields and state sources must be safe for concurrent calls.

Observation reports standard HTTP methods and protocol versions verbatim and
classifies every other value as `OTHER`. Route and client-class metadata are
caller-owned classifications with fixed byte bounds; they must not contain raw
request targets or identities. Negative durations from an injected clock are
clamped to zero. Metadata is extracted once after downstream routing completes,
and extractor panics produce empty metadata without corrupting the response.

`observe.RecordRoute` lets route-local middleware publish one bounded route
classification to an outer observer even when a router clones the request.
It is request-scoped, synchronized, returns false when observation is absent,
and never imports or discovers a router implementation.

`When` evaluates its predicate once per request. Predicate panic propagates.
Cancellation is available through the request context; the condition does not
invent an error channel or recover policy. Conditional decorators that resolve
to nil remain construction errors when the chain is resolved.

Each subpackage's exported policy documents its defaults and bounds in Go doc.
Configured proxy prefixes, content types, compression exclusions, deadlines,
and admission waits have operation-specific bounds, not one process-wide memory
or execution-time ceiling. See [existing limits](behavior.md#existing-implementation-limits)
for deferred chain admission, negotiation and buffered-timeout caveats.

## Capture before sending

Use `responselimit.New` for a synchronous handler whose output needs inspection
before any part reaches the client. The buffer has no network writer. For
example, to refuse an oversized payload without copying its headers:

```go
response, err := responselimit.New(1 << 20)
if err != nil {
    http.Error(writer, "invalid response limit", http.StatusInternalServerError)
    return
}
next.ServeHTTP(response, request)
if response.Overflowed() {
    writer.WriteHeader(http.StatusInternalServerError)
    return
}
for key, values := range response.Header() {
    writer.Header()[key] = append([]string(nil), values...)
}
writer.WriteHeader(response.Status())
_, _ = writer.Write(response.Bytes())
```

The header map starts empty. Seed it with independent copies if the handler
must see outer headers. It stays mutable, even after the first status. The
first status wins, including a 1xx code. A write selects 200 if no status
was set. An empty capture reports 200 without committing anything.

The limit is 1 byte to 16 MiB of payload, not a budget for headers or total
heap. A write that does not fit returns zero and `ErrResponseTooLarge`.
The buffer keeps earlier bytes. A smaller later write can still fit, so
always check `Overflowed` before reading the result, even if the last write
succeeded. Treat `Bytes` as a borrowed, read-only view. If a transformation
can expand the response, check its final length separately.

Use a fresh buffer per request. Wait for the handler to return before using
its output. The buffer never starts a goroutine, closes a connection, imposes
a deadline, or catches a panic. It is not a streaming or upgrade transport.
Use a real writer for informational responses, trailers and streaming.
