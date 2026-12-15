package cors_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/faustbrian/go-http-middleware/v2/cors"
)

// The canonical oracles below are the WHATWG URL host serializations a
// browser sends in Origin, written out by hand rather than derived from the
// implementation under test.
func TestIPLiteralOriginsUseBrowserSerialization(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		configured string
		canonical  string
	}{
		{"canonical IPv4", "http://127.0.0.1", "http://127.0.0.1"},
		{"canonical IPv6", "http://[2001:db8::1]", "http://[2001:db8::1]"},
		{"canonical IPv6 loopback with port", "http://[::1]:8080", "http://[::1]:8080"},
		{"IPv6 leading zeros", "http://[2001:0db8:0::1]", "http://[2001:db8::1]"},
		{"IPv6 uppercase uncompressed", "https://[2001:DB8:0:0:0:0:0:1]:8443", "https://[2001:db8::1]:8443"},
		{"IPv6 first longest zero run", "http://[1:0:0:2:0:0:0:3]", "http://[1:0:0:2::3]"},
		{"IPv6 single zero piece stays", "http://[1:0:2:3:4:5:6:7]", "http://[1:0:2:3:4:5:6:7]"},
		{"IPv4-mapped IPv6 uses hex pieces", "http://[::ffff:1.2.3.4]", "http://[::ffff:102:304]"},
		{"IPv4 two-part shorthand", "http://127.1", "http://127.0.0.1"},
		{"IPv4 three-part shorthand", "http://10.1.2", "http://10.1.0.2"},
		{"IPv4 single number", "http://2130706433", "http://127.0.0.1"},
		{"IPv4 hexadecimal", "http://0x7F.0.0.1", "http://127.0.0.1"},
		{"IPv4 trailing dot", "http://127.0.0.1.", "http://127.0.0.1"},
		{"IPv4 full-width digits", "http://１２７.0.0.1", "http://127.0.0.1"},
		{"IPv4 default port", "http://127.1:80", "http://127.0.0.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			middleware, err := cors.New(cors.Policy{AllowedOrigins: []string{tc.configured}, AllowedMethods: []string{http.MethodGet}})
			if err != nil {
				t.Fatalf("New(%q): %v", tc.configured, err)
			}
			for _, method := range []string{http.MethodOptions, http.MethodGet} {
				called := false
				req := httptest.NewRequest(method, "/", nil)
				req.Header.Set("Origin", tc.canonical)
				if method == http.MethodOptions {
					req.Header.Set("Access-Control-Request-Method", http.MethodGet)
				}
				recorder := httptest.NewRecorder()
				middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					called = true
					w.WriteHeader(http.StatusAccepted)
				})).ServeHTTP(recorder, req)
				wantStatus := http.StatusAccepted
				if method == http.MethodOptions {
					wantStatus = http.StatusNoContent
				}
				if recorder.Code != wantStatus || called != (method == http.MethodGet) || recorder.Header().Get("Access-Control-Allow-Origin") != tc.canonical {
					t.Fatalf("policy %q, %s origin %q: status=%d called=%v ACAO=%q; want status=%d ACAO=%q", tc.configured, method, tc.canonical, recorder.Code, called, recorder.Header().Get("Access-Control-Allow-Origin"), wantStatus, tc.canonical)
				}
			}
		})
	}
}

// A browser cannot produce these hosts: WHATWG URL parsing fails for them, so
// configuring one is a policy error rather than an entry that never matches.
func TestUnserializableIPLiteralOriginsAreRejected(t *testing.T) {
	t.Parallel()

	for _, configured := range []string{
		"http://256.0.0.1",
		"http://1.2.3.4.5",
		"http://127.0.0.0x100",
		"http://4294967296",
		"http://example.123",
		"http://example.0x1",
		"http://09.0.0.1",
		"http://[fe80::1%25en0]",
		"http://192.168.001.010",
		"http://0177.0.0.1",
		"http://00",
	} {
		if _, err := cors.New(cors.Policy{AllowedOrigins: []string{configured}}); !errors.Is(err, cors.ErrInvalidPolicy) {
			t.Fatalf("New(%q) error = %v, want ErrInvalidPolicy", configured, err)
		}
	}
}

// Leading-zero IPv4 labels are octal to a browser. A configured entry in that
// form is rejected, but a received Origin is still serialized as a browser
// would, so it can never alias a configured dotted-decimal entry.
func TestLeadingZeroIPv4LabelsAreOctalOnlyForReceivedOrigins(t *testing.T) {
	t.Parallel()

	middleware, err := cors.New(cors.Policy{AllowedOrigins: []string{"http://192.168.1.8"}, AllowedMethods: []string{http.MethodGet}})
	if err != nil {
		t.Fatal(err)
	}
	for origin, want := range map[string]string{
		"http://192.168.001.010": "http://192.168.1.8",
		"http://192.168.1.010":   "http://192.168.1.8",
		"http://192.168.1.10":    "",
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Origin", origin)
		recorder := httptest.NewRecorder()
		middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(recorder, req)
		if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != want {
			t.Fatalf("origin %q: ACAO=%q, want %q", origin, got, want)
		}
	}
}
