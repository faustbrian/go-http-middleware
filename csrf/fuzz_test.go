package csrf_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/faustbrian/go-http-middleware/v2/csrf"
)

// FuzzUnsafeCrossSiteRequest never lets an unsafe request marked cross-site
// reach the handler unless its Origin is exactly the trusted origin.
func FuzzUnsafeCrossSiteRequest(f *testing.F) {
	for _, seed := range []string{"https://partner.example", "https://evil.example", "null", "", "https://PARTNER.example"} {
		f.Add(http.MethodPost, seed)
	}
	f.Add("DELETE", "https://partner.example:443")
	middleware, err := csrf.New(csrf.Policy{TrustedOrigins: []string{"https://partner.example"}})
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, method, origin string) {
		if method == "" || method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
			return
		}
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Method = method
		req.Header["Sec-Fetch-Site"] = []string{"cross-site"}
		req.Header["Origin"] = []string{origin}
		called := false
		recorder := httptest.NewRecorder()
		middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })).ServeHTTP(recorder, req)
		if called != (origin == "https://partner.example") {
			t.Fatalf("%q origin %q: called=%v status=%d", method, origin, called, recorder.Code)
		}
	})
}
