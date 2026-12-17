# Compatibility

[Documentation map](index.md) · [Repository README](../README.md)
[Next: Adoption guides](adoption.md)

The public contract is Go 1.27.0 `net/http`. CI checks each pull request's
exported API against its base with apidiff. Incompatible changes require a new major version, changelog,
and migration notes.

HTTP/1.1 and HTTP/2 real-listener tests cover final responses, trailers,
informational responses, flushing, and protocol-specific hijacking. HTTP/3 is
not directly implemented;
generic HTTP semantics remain transport-neutral, but deployments must validate
their own HTTP/3 server adapter.

The package uses `httpsnoop` to preserve the exact standard optional interface
set on tracking/header wrappers. Buffered compression and timeout replay are
documented exceptions. Deprecated `CloseNotifier` can be preserved by the
underlying helper but is not part of this package's public promise.

No unsafe, cgo, `go:linkname`, reflection discovery, or runtime patching is
used. The root module does not require sibling owning packages.

The [specification decision register](specification-decisions.md) separates
normative behavior from defensive and application policy. A changed decision
requires compatibility review even when the previous behavior was not part of
the exported Go API.
