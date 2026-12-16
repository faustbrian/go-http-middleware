package csrf_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/faustbrian/go-http-middleware/v2/csrf"
)

type request struct {
	method   string
	target   string
	site     string
	origin   string
	wantPass bool
}

func serve(t *testing.T, middleware func(http.Handler) http.Handler, tc request) *httptest.ResponseRecorder {
	t.Helper()
	called := false
	req := httptest.NewRequest(tc.method, tc.target, nil)
	req.Host = "app.example"
	if tc.site != "" {
		req.Header.Set("Sec-Fetch-Site", tc.site)
	}
	if tc.origin != "" {
		req.Header.Set("Origin", tc.origin)
	}
	recorder := httptest.NewRecorder()
	middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusAccepted)
	})).ServeHTTP(recorder, req)
	wantStatus := http.StatusForbidden
	if tc.wantPass {
		wantStatus = http.StatusAccepted
	}
	if called != tc.wantPass || recorder.Code != wantStatus {
		t.Fatalf("%s %s site=%q origin=%q: status=%d called=%v; want status=%d", tc.method, tc.target, tc.site, tc.origin, recorder.Code, called, wantStatus)
	}
	return recorder
}

func TestCrossOriginUnsafeRequestsAreRejected(t *testing.T) {
	t.Parallel()

	middleware, err := csrf.New(csrf.Policy{
		TrustedOrigins: []string{"https://partner.example", "http://[2001:db8::1]:8080"},
		BypassPatterns: []string{"POST /webhooks/{provider}"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []request{
		{http.MethodPost, "/account", "cross-site", "https://evil.example", false},
		{http.MethodPost, "/account", "same-site", "https://sibling.app.example", false},
		{http.MethodPut, "/account", "cross-site", "", false},
		{http.MethodDelete, "/account", "cross-site", "https://evil.example", false},
		{http.MethodPatch, "/account", "", "https://evil.example", false},
		{http.MethodPost, "/account", "", "null", false},
		{http.MethodPost, "/account", "same-origin", "https://app.example", true},
		{http.MethodPost, "/account", "none", "", true},
		{http.MethodPost, "/account", "", "https://app.example", true},
		{http.MethodPost, "/account", "", "", true},
		{http.MethodGet, "/account", "cross-site", "https://evil.example", true},
		{http.MethodHead, "/account", "cross-site", "https://evil.example", true},
		{http.MethodOptions, "/account", "cross-site", "https://evil.example", true},
		{http.MethodPost, "/account", "cross-site", "https://partner.example", true},
		{http.MethodPost, "/account", "", "https://partner.example", true},
		{http.MethodPost, "/account", "cross-site", "http://[2001:db8::1]:8080", true},
		{http.MethodPost, "/account", "cross-site", "https://partner.example:443", true},
		{http.MethodPost, "/account", "cross-site", "https://PARTNER.example", true},
		{http.MethodPost, "/account", "cross-site", "https://partner.example:8443", false},
		{http.MethodPost, "/account", "cross-site", "http://partner.example", false},
		{http.MethodPost, "/account", "cross-site", "http://[2001:0db8::1]:8080", true},
		{http.MethodPost, "/webhooks/stripe", "cross-site", "https://evil.example", true},
		{http.MethodPut, "/webhooks/stripe", "cross-site", "https://evil.example", false},
		{http.MethodPost, "/webhooks/stripe/extra", "cross-site", "https://evil.example", false},
		{http.MethodPost, "/webhooks/../account", "cross-site", "https://evil.example", false},
	} {
		recorder := serve(t, middleware, tc)
		if !tc.wantPass {
			if body := recorder.Body.String(); body != "cross-origin request denied\n" || recorder.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("deny response body=%q headers=%v", body, recorder.Header())
			}
		}
	}
}

func TestDenyHandlerReplacesDefaultResponse(t *testing.T) {
	t.Parallel()

	middleware, err := csrf.New(csrf.Policy{Deny: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})})
	if err != nil {
		t.Fatal(err)
	}
	called := false
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	recorder := httptest.NewRecorder()
	middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })).ServeHTTP(recorder, req)
	if called || recorder.Code != http.StatusTeapot {
		t.Fatalf("status=%d called=%v", recorder.Code, called)
	}
}

func TestInvalidPolicyIsRejected(t *testing.T) {
	t.Parallel()

	tooMany := make([]string, 257)
	for index := range tooMany {
		tooMany[index] = "https://app.example"
	}
	for _, tc := range []struct {
		name   string
		policy csrf.Policy
	}{
		{"too many origins", csrf.Policy{TrustedOrigins: tooMany}},
		{"too many patterns", csrf.Policy{BypassPatterns: tooMany}},
		{"empty origin", csrf.Policy{TrustedOrigins: []string{""}}},
		{"long origin", csrf.Policy{TrustedOrigins: []string{"https://" + strings.Repeat("a", 2048) + ".example"}}},
		{"no scheme", csrf.Policy{TrustedOrigins: []string{"partner.example"}}},
		{"other scheme", csrf.Policy{TrustedOrigins: []string{"ftp://partner.example"}}},
		{"empty port", csrf.Policy{TrustedOrigins: []string{"https://partner.example:"}}},
		{"port out of range", csrf.Policy{TrustedOrigins: []string{"https://partner.example:65536"}}},
		{"trailing slash", csrf.Policy{TrustedOrigins: []string{"https://partner.example/"}}},
		{"path", csrf.Policy{TrustedOrigins: []string{"https://partner.example/app"}}},
		{"query", csrf.Policy{TrustedOrigins: []string{"https://partner.example?x"}}},
		{"fragment", csrf.Policy{TrustedOrigins: []string{"https://partner.example#x"}}},
		{"user information", csrf.Policy{TrustedOrigins: []string{"https://user@partner.example"}}},
		{"null origin", csrf.Policy{TrustedOrigins: []string{"null"}}},
		{"wildcard origin", csrf.Policy{TrustedOrigins: []string{"*"}}},
		{"invalid IPv4", csrf.Policy{TrustedOrigins: []string{"http://256.0.0.1"}}},
		{"numeric last label", csrf.Policy{TrustedOrigins: []string{"http://example.123"}}},
		{"IPv6 zone", csrf.Policy{TrustedOrigins: []string{"http://[fe80::1%25en0]"}}},
		{"octal IPv4", csrf.Policy{TrustedOrigins: []string{"http://192.168.001.010"}}},
		{"leading zero port", csrf.Policy{TrustedOrigins: []string{"https://partner.example:08443"}}},
		{"zero-padded default port", csrf.Policy{TrustedOrigins: []string{"https://partner.example:0443"}}},
		{"empty pattern", csrf.Policy{BypassPatterns: []string{""}}},
		{"malformed pattern", csrf.Policy{BypassPatterns: []string{"POST /webhooks/{"}}},
		{"conflicting patterns", csrf.Policy{BypassPatterns: []string{"POST /hooks/{a}", "POST /hooks/{b}"}}},
	} {
		middleware, err := csrf.New(tc.policy)
		var configuration *csrf.ConfigError
		if middleware != nil || !errors.As(err, &configuration) || !errors.Is(err, csrf.ErrInvalidPolicy) || configuration.Error() == "" {
			t.Fatalf("%s: New error = %v", tc.name, err)
		}
	}
	for _, origin := range []string{
		"https://partner.example", "http://127.0.0.1:8080", "http://[::1]", "https://xn--bcher-kva.example", "https://partner.example:8443",
		"HTTPS://Partner.example", "https://partner.example:443", "https://bücher.example", "http://127.1", "http://[2001:0db8:0::1]",
		"http://[::ffff:1.2.3.4]", "https://partner.example?",
	} {
		if _, err := csrf.New(csrf.Policy{TrustedOrigins: []string{origin}}); err != nil {
			t.Fatalf("canonical origin %q rejected: %v", origin, err)
		}
	}
}

func TestSubtreeAndMethodlessBypassPatterns(t *testing.T) {
	t.Parallel()

	middleware, err := csrf.New(csrf.Policy{BypassPatterns: []string{"/public/", "/hooks/{id}"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []request{
		{http.MethodPost, "/public/", "cross-site", "https://evil.example", true},
		{http.MethodDelete, "/public/a/b/c", "cross-site", "https://evil.example", true},
		{http.MethodPost, "/public", "cross-site", "https://evil.example", false},
		{http.MethodPut, "/hooks/1", "cross-site", "https://evil.example", true},
		{http.MethodPatch, "/hooks/1", "cross-site", "https://evil.example", true},
		{http.MethodPost, "/hooks/1/x", "cross-site", "https://evil.example", false},
		{http.MethodPost, "/account", "cross-site", "https://evil.example", false},
	} {
		serve(t, middleware, tc)
	}
}

// The trusted-origin fallback admits a request rejected by
// CrossOriginProtection only when it carries exactly one Origin that parses
// and serializes to a trusted origin.
func TestTrustedOriginFallbackRequiresOneParsableTrustedOrigin(t *testing.T) {
	t.Parallel()

	middleware, err := csrf.New(csrf.Policy{TrustedOrigins: []string{"https://partner.example"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		site    string
		origins []string
		pass    bool
	}{
		{"trusted", "cross-site", []string{"https://partner.example"}, true},
		{"trusted without Sec-Fetch-Site", "", []string{"https://partner.example"}, true},
		{"trusted same-site", "same-site", []string{"https://partner.example"}, true},
		{"untrusted cross-site", "cross-site", []string{"https://evil.example"}, false},
		{"missing Origin", "cross-site", nil, false},
		{"empty Origin", "cross-site", []string{""}, false},
		{"unparsable Origin", "cross-site", []string{"https://partner.example/path"}, false},
		{"Origin with spaces", "cross-site", []string{" https://partner.example"}, false},
		{"null Origin", "cross-site", []string{"null"}, false},
		{"null Origin without Sec-Fetch-Site", "", []string{"null"}, false},
		{"two Origin values", "cross-site", []string{"https://partner.example", "https://partner.example"}, false},
		{"trusted then untrusted", "cross-site", []string{"https://partner.example", "https://evil.example"}, false},
	} {
		called := false
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/account", nil)
		req.Host = "app.example"
		if tc.site != "" {
			req.Header.Set("Sec-Fetch-Site", tc.site)
		}
		req.Header["Origin"] = tc.origins
		recorder := httptest.NewRecorder()
		middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })).ServeHTTP(recorder, req)
		if called != tc.pass || (!tc.pass && recorder.Code != http.StatusForbidden) {
			t.Fatalf("%s: status=%d called=%v; want called=%v", tc.name, recorder.Code, called, tc.pass)
		}
	}
}
