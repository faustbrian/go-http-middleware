package middleware_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/faustbrian/go-http-middleware/v2/cors"
	"github.com/faustbrian/go-http-middleware/v2/csrf"
)

// TestCORSAndCSRFClassifyOriginsIdentically configures each middleware with the
// same origin and sends the same Origin, so both must agree on whether the
// entry is valid and whether the request comes from that origin.
func TestCORSAndCSRFClassifyOriginsIdentically(t *testing.T) {
	t.Parallel()

	const (
		invalid = iota
		admit
		deny
	)
	for _, tc := range []struct {
		name, configured, received string
		want                       int
	}{
		{"canonical IPv4", "http://127.0.0.1", "http://127.0.0.1", admit},
		{"IPv4 shorthand", "http://127.1", "http://127.0.0.1", admit},
		{"IPv4 hexadecimal", "http://0x7f.0.0.1", "http://127.0.0.1", admit},
		{"IPv4 trailing dot", "http://127.0.0.1.", "http://127.0.0.1", admit},
		{"other IPv4", "http://127.0.0.1", "http://127.0.0.2", deny},
		{"octal IPv4 entry", "http://192.168.001.010", "http://192.168.1.8", invalid},
		{"invalid IPv4", "http://256.0.0.1", "http://256.0.0.1", invalid},
		{"numeric last label", "http://example.123", "http://example.123", invalid},
		{"canonical IPv6", "http://[2001:db8::1]:8080", "http://[2001:db8::1]:8080", admit},
		{"uncompressed IPv6", "http://[2001:0DB8:0:0:0:0:0:1]", "http://[2001:db8::1]", admit},
		{"IPv4-mapped IPv6", "http://[::ffff:1.2.3.4]", "http://[::ffff:102:304]", admit},
		{"IPv6 zone", "http://[fe80::1%25en0]", "http://[fe80::1]", invalid},
		{"uppercase scheme and host", "HTTPS://Partner.Example", "https://partner.example", admit},
		{"uppercase received origin", "https://partner.example", "HTTPS://PARTNER.EXAMPLE", admit},
		{"default https port", "https://partner.example:443", "https://partner.example", admit},
		{"default http port", "http://partner.example:80", "http://partner.example", admit},
		{"received default port", "https://partner.example", "https://partner.example:443", admit},
		// A browser sends :8443, so an entry written :08443 must match it.
		{"leading-zero port", "https://partner.example:08443", "https://partner.example:8443", admit},
		{"leading-zero port, other port", "https://partner.example:08443", "https://partner.example:443", deny},
		{"zero-padded default port", "https://partner.example:0443", "https://partner.example", admit},
		{"received leading-zero port", "https://partner.example:8443", "https://partner.example:08443", admit},
		{"other port", "https://partner.example", "https://partner.example:8443", deny},
		{"other scheme", "https://partner.example", "http://partner.example", deny},
		{"domain trailing dot", "https://partner.example.", "https://partner.example.", admit},
		{"domain trailing dot is a different host", "https://partner.example.", "https://partner.example", deny},
		{"Unicode host", "https://bücher.example", "https://xn--bcher-kva.example", admit},
		{"other host", "https://partner.example", "https://evil.example", deny},
		{"opaque received origin", "https://partner.example", "null", deny},
		{"path", "https://partner.example/", "https://partner.example", invalid},
		{"empty query", "https://partner.example?", "https://partner.example", admit},
		{"user information", "https://user@partner.example", "https://partner.example", invalid},
		{"other URL scheme", "ftp://partner.example", "ftp://partner.example", invalid},
		{"underscore host", "https://a_b.example", "https://a_b.example", invalid},
	} {
		// cors echoes the browser serialization of the received Origin.
		wantAllowOrigin := map[string]string{
			"leading-zero port":          "https://partner.example:8443",
			"received leading-zero port": "https://partner.example:8443",
			"zero-padded default port":   "https://partner.example",
			"uppercase received origin":  "https://partner.example",
			"received default port":      "https://partner.example",
		}[tc.name]
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			corsMiddleware, corsErr := cors.New(cors.Policy{AllowedOrigins: []string{tc.configured}})
			csrfMiddleware, csrfErr := csrf.New(csrf.Policy{TrustedOrigins: []string{tc.configured}})
			if tc.want == invalid {
				if !errors.Is(corsErr, cors.ErrInvalidPolicy) || !errors.Is(csrfErr, csrf.ErrInvalidPolicy) {
					t.Fatalf("configured %q: cors error %v, csrf error %v; want both invalid", tc.configured, corsErr, csrfErr)
				}
				return
			}
			if corsErr != nil || csrfErr != nil {
				t.Fatalf("configured %q: cors error %v, csrf error %v", tc.configured, corsErr, csrfErr)
			}

			corsRequest := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			corsRequest.Header.Set("Origin", tc.received)
			corsRecorder := httptest.NewRecorder()
			corsMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(corsRecorder, corsRequest)
			allowOrigin := corsRecorder.Header().Get("Access-Control-Allow-Origin")
			corsAdmitted := allowOrigin != ""
			if wantAllowOrigin != "" && allowOrigin != wantAllowOrigin {
				t.Fatalf("configured %q, Origin %q: Access-Control-Allow-Origin = %q, want %q",
					tc.configured, tc.received, allowOrigin, wantAllowOrigin)
			}

			csrfAdmitted := false
			csrfRequest := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			csrfRequest.Host = "app.example"
			csrfRequest.Header.Set("Sec-Fetch-Site", "cross-site")
			csrfRequest.Header.Set("Origin", tc.received)
			csrfMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { csrfAdmitted = true })).ServeHTTP(httptest.NewRecorder(), csrfRequest)

			if corsAdmitted != (tc.want == admit) || csrfAdmitted != (tc.want == admit) {
				t.Fatalf("configured %q, Origin %q: cors admitted=%v, csrf admitted=%v; want admitted=%v",
					tc.configured, tc.received, corsAdmitted, csrfAdmitted, tc.want == admit)
			}
		})
	}
}
