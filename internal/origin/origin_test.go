package origin

import "testing"

func TestExactRejectsEveryNonCanonicalSpelling(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, raw, canonical string
	}{
		{"canonical domain", "https://partner.example", "https://partner.example"},
		{"canonical port", "https://partner.example:8443", "https://partner.example:8443"},
		{"canonical IPv4", "http://127.0.0.1", "http://127.0.0.1"},
		{"canonical IPv6", "http://[2001:db8::1]:8080", "http://[2001:db8::1]:8080"},
		{"domain trailing dot is part of the host", "https://partner.example.", "https://partner.example."},
		{"opaque origin", "null", "null"},
		{"uppercase scheme", "HTTPS://partner.example", "https://partner.example"},
		{"uppercase host", "https://Partner.EXAMPLE", "https://partner.example"},
		{"Unicode host", "https://bücher.example", "https://xn--bcher-kva.example"},
		{"default https port", "https://partner.example:443", "https://partner.example"},
		{"default http port", "http://partner.example:80", "http://partner.example"},
		{"IPv4 shorthand", "http://127.1", "http://127.0.0.1"},
		{"IPv4 hexadecimal", "http://0x7F.0.0.1", "http://127.0.0.1"},
		{"IPv4 trailing dot", "http://127.0.0.1.", "http://127.0.0.1"},
		{"uncompressed IPv6", "http://[2001:0DB8:0:0:0:0:0:1]", "http://[2001:db8::1]"},
		{"IPv4-mapped IPv6", "http://[::ffff:1.2.3.4]", "http://[::ffff:102:304]"},
		{"empty query", "https://partner.example?", "https://partner.example"},
	} {
		configured, ok := Configured(tc.raw)
		if !ok || configured != tc.canonical {
			t.Fatalf("%s: Configured(%q) = %q, %v; want %q", tc.name, tc.raw, configured, ok, tc.canonical)
		}
		if exact := Exact(tc.raw); exact != (tc.raw == tc.canonical) {
			t.Fatalf("%s: Exact(%q) = %v", tc.name, tc.raw, exact)
		}
	}
}

func TestConfiguredAndReceivedDifferOnlyOnOctal(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"http://0177.0.0.1", "http://192.168.001.010", "http://00"} {
		if _, ok := Configured(raw); ok || Exact(raw) {
			t.Fatalf("Configured(%q) accepted an octal label", raw)
		}
		if _, ok := Received(raw); !ok {
			t.Fatalf("Received(%q) rejected a browser-parsable host", raw)
		}
	}
	for _, raw := range []string{
		"", " https://partner.example", "*", "partner.example", "ftp://partner.example", "https://user@partner.example",
		"https://partner.example/", "https://partner.example/app", "https://partner.example?x",
		"https://partner.example#x", "https://partner.example:", "https://partner.example:65536", "http://256.0.0.1",
		"http://1.2.3.4.5", "http://example.123", "http://[127.0.0.1]", "http://[fe80::1%25en0]", "https://a_b.example",
		"https://ex%61mple.com",
	} {
		_, configured := Configured(raw)
		_, received := Received(raw)
		if configured || received || Exact(raw) {
			t.Fatalf("%q: Configured=%v Received=%v Exact=%v; want all rejected", raw, configured, received, Exact(raw))
		}
	}
}
