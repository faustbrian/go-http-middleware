package origin

import (
	"net/netip"
	"strings"
	"testing"
)

// FuzzCanonicalOriginIsIdempotent checks that a serialized origin is a fixed
// point of both serializers and of Exact, and that any IPv6 host round-trips through netip.
func FuzzCanonicalOriginIsIdempotent(f *testing.F) {
	for _, seed := range []string{
		"http://127.1", "http://0x7f.0.0.1", "http://0177.0.0.1", "http://2130706433", "http://127.0.0.1.",
		"http://[2001:0db8:0::1]", "http://[::ffff:1.2.3.4]", "https://BÜCHER.example:443", "http://a.0xfffffffffffffffffg",
		"http://256.0.0.1", "http://example.123", "null",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		serialized, ok := Received(raw)
		if !ok {
			return
		}
		if again, ok := Received(serialized); !ok || again != serialized {
			t.Fatalf("Received(%q) = %q, then %q, %v", raw, serialized, again, ok)
		}
		// Serialization keeps a port as written, so Exact accepts a serialized
		// origin exactly when its port has no leading zero.
		if Exact(serialized) != CanonicalPort(serialized) {
			t.Fatalf("Exact(%q) = %v, CanonicalPort = %v", serialized, Exact(serialized), CanonicalPort(serialized))
		}
		if configured, ok := Configured(serialized); !ok || configured != serialized {
			t.Fatalf("Configured(%q) = %q, %v", serialized, configured, ok)
		}
		start, end := strings.IndexByte(serialized, '['), strings.IndexByte(serialized, ']')
		if start < 0 {
			return
		}
		address, err := netip.ParseAddr(serialized[start+1 : end])
		if err != nil || serializeIPv6(address.As16()) != serialized[start+1:end] {
			t.Fatalf("IPv6 host of %q does not round-trip: %v", serialized, err)
		}
	})
}
