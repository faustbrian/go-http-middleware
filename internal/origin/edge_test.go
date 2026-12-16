package origin

import (
	"math"
	"net/netip"
	"testing"
)

func TestIPv4NumberAndIPv6SerializationEdges(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		label string
		want  uint64
		ok    bool
	}{
		{"", 0, false}, {"0", 0, true}, {"0x", 0, true}, {"00", 0, true}, {"010", 8, true}, {"0x1F", 31, true},
		{"255", 255, true}, {"+1", 0, false}, {"-1", 0, false}, {"1_0", 0, false}, {"08", 0, false}, {"0xg", 0, false},
		{"99999999999999999999999", math.MaxUint64, true}, {"0xfffffffffffffffffff", math.MaxUint64, true},
		{"99999999999999999999x", 0, false}, {"0xfffffffffffffffffg", 0, false}, {"0778", 0, false},
	} {
		if got, ok := parseIPv4Number(tc.label); got != tc.want || ok != tc.ok {
			t.Fatalf("parseIPv4Number(%q) = %d, %v; want %d, %v", tc.label, got, ok, tc.want, tc.ok)
		}
	}
	for _, tc := range []struct{ raw, want string }{
		{"::", "::"}, {"::1", "::1"}, {"1::", "1::"}, {"1:2:3:4:5:6:7:8", "1:2:3:4:5:6:7:8"},
		{"1:0:0:2:0:0:3:4", "1::2:0:0:3:4"}, {"0:0:1:0:0:0:0:0", "0:0:1::"},
	} {
		if got := serializeIPv6(netip.MustParseAddr(tc.raw).As16()); got != tc.want {
			t.Fatalf("serializeIPv6(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
	for _, raw := range []string{"http://a.99999999999999999999x", "http://a.0xfffffffffffffffffg"} {
		if got, ok := Received(raw); !ok || got != raw {
			t.Fatalf("Received(%q) = %q, %v; want the domain unchanged", raw, got, ok)
		}
	}
	if got, ok := Received("http://0177.0.0.1"); !ok || got != "http://127.0.0.1" {
		t.Fatalf("received octal origin = %q, %v", got, ok)
	}
	if _, ok := Configured("http://0177.0.0.1"); ok {
		t.Fatal("configured octal origin accepted")
	}
	for _, raw := range []string{"http://[127.0.0.1]", "http://0x100000000"} {
		if got, ok := Received(raw); ok {
			t.Fatalf("Received(%q) = %q, want rejection", raw, got)
		}
	}
}
