package trustedhost_test

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/faustbrian/go-http-middleware/v2/trustedhost"
)

// FuzzHostAllowlist admits a request only when its host, without port, is an
// exact listed name or a strict subdomain of the wildcard entry.
func FuzzHostAllowlist(f *testing.F) {
	for _, seed := range []string{"app.example", "APP.example:8080", "a.tenants.example", "tenants.example", "evil.example", "", "[::1]:80", "app.example.", "app.example:0"} {
		f.Add(seed)
	}
	middleware, err := trustedhost.New(trustedhost.Policy{Hosts: []string{"app.example", "*.tenants.example"}})
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, host string) {
		called := false
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = host
		recorder := httptest.NewRecorder()
		middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })).ServeHTTP(recorder, req)
		if !called {
			if recorder.Code != http.StatusMisdirectedRequest {
				t.Fatalf("Host %q: status %d", host, recorder.Code)
			}
			return
		}
		name := host
		if split, _, err := net.SplitHostPort(host); err == nil {
			name = split
		}
		name = strings.ToLower(name)
		subdomain := strings.HasSuffix(name, ".tenants.example") && len(name) > len(".tenants.example")
		if name != "app.example" && !subdomain {
			t.Fatalf("Host %q admitted", host)
		}
	})
}
