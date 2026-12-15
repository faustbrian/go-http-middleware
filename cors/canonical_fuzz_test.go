package cors

import (
	"net/netip"
	"strings"
	"testing"
)

// FuzzCanonicalOriginIsIdempotent checks that a serialized origin is a fixed
// point of both serializers and that any IPv6 host round-trips through netip.
func FuzzCanonicalOriginIsIdempotent(f *testing.F) {
	for _, seed := range []string{
		"http://127.1", "http://0x7f.0.0.1", "http://0177.0.0.1", "http://2130706433", "http://127.0.0.1.",
		"http://[2001:0db8:0::1]", "http://[::ffff:1.2.3.4]", "https://BÜCHER.example:443", "http://a.0xfffffffffffffffffg",
		"http://256.0.0.1", "http://example.123", "null",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		origin, ok := canonicalOrigin(raw)
		if !ok {
			return
		}
		if again, ok := canonicalOrigin(origin); !ok || again != origin {
			t.Fatalf("canonicalOrigin(%q) = %q, then %q, %v", raw, origin, again, ok)
		}
		if configured, ok := canonicalConfiguredOrigin(origin); !ok || configured != origin {
			t.Fatalf("canonicalConfiguredOrigin(%q) = %q, %v", origin, configured, ok)
		}
		start, end := strings.IndexByte(origin, '['), strings.IndexByte(origin, ']')
		if start < 0 {
			return
		}
		address, err := netip.ParseAddr(origin[start+1 : end])
		if err != nil || serializeIPv6(address.As16()) != origin[start+1:end] {
			t.Fatalf("IPv6 host of %q does not round-trip: %v", origin, err)
		}
	})
}
