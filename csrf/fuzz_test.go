package csrf_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/idna"

	"github.com/faustbrian/go-http-middleware/v2/csrf"
	"github.com/faustbrian/go-http-middleware/v2/internal/origin"
)

// FuzzUnsafeCrossSiteRequest never lets an unsafe request marked cross-site
// reach the handler unless its Origin serializes to the trusted origin.
func FuzzUnsafeCrossSiteRequest(f *testing.F) {
	for _, seed := range []string{"https://partner.example", "https://evil.example", "null", "", "https://PARTNER.example"} {
		f.Add(http.MethodPost, seed)
	}
	f.Add("DELETE", "https://partner.example:443")
	f.Add(http.MethodPost, "https://partner.example:0443")
	middleware, err := csrf.New(csrf.Policy{TrustedOrigins: []string{"https://partner.example"}})
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, method, value string) {
		if method == "" || method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
			return
		}
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Method = method
		req.Header["Sec-Fetch-Site"] = []string{"cross-site"}
		req.Header["Origin"] = []string{value}
		called := false
		recorder := httptest.NewRecorder()
		middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })).ServeHTTP(recorder, req)
		canonical, ok := origin.Received(value)
		if called != (ok && canonical == "https://partner.example") {
			t.Fatalf("%q origin %q: called=%v status=%d", method, value, called, recorder.Code)
		}
		// Independent of internal/origin: an admitted Origin must name the
		// trusted scheme, host and port by net/url and IDNA alone.
		if called {
			parsed, err := url.Parse(value)
			if err != nil {
				t.Fatalf("admitted unparsable origin %q: %v", value, err)
			}
			host, err := idna.Lookup.ToASCII(parsed.Hostname())
			// A browser reads the port as a decimal number, so :0443 is :443.
			port, portErr := strconv.ParseUint(parsed.Port(), 10, 16)
			if !strings.EqualFold(parsed.Scheme, "https") || err != nil || strings.ToLower(host) != "partner.example" ||
				(parsed.Port() != "" && (portErr != nil || port != 443)) {
				t.Fatalf("admitted origin %q: scheme=%q host=%q port=%q", value, parsed.Scheme, host, parsed.Port())
			}
		}
	})
}
