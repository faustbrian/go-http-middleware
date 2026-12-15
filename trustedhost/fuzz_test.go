package trustedhost_test

import (
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/faustbrian/go-http-middleware/v2/trustedhost"
)

// FuzzHostAllowlist admits a request only when its host, without port, is an
// exact listed name or a strict subdomain of the wildcard entry.
func FuzzHostAllowlist(f *testing.F) {
	for _, seed := range []string{"app.example", "APP.example:8080", "a.tenants.example", "tenants.example", "evil.example", "", "[::1]:80", "app.example.", "app.example:0", "..tenants.example", "x'(=).tenants.example", "*.tenants.example"} {
		f.Add(seed)
	}
	middleware, err := trustedhost.New(trustedhost.Policy{Hosts: []string{"app.example", "*.tenants.example"}})
	if err != nil {
		f.Fatal(err)
	}
	// The oracle restates the allowlist from the RFC 1123 label grammar,
	// independently of the middleware's parsing and suffix matching.
	label := regexp.MustCompile(`^[a-z0-9-]{1,63}$`)
	f.Fuzz(func(t *testing.T, host string) {
		called := false
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = host
		recorder := httptest.NewRecorder()
		middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })).ServeHTTP(recorder, req)
		if !called {
			if recorder.Code != http.StatusMisdirectedRequest && recorder.Code != http.StatusBadRequest {
				t.Fatalf("Host %q: status %d", host, recorder.Code)
			}
			return
		}
		name := host
		if split, port, err := net.SplitHostPort(host); err == nil {
			if _, err := strconv.ParseUint(port, 10, 16); err != nil {
				t.Fatalf("Host %q admitted with port %q", host, port)
			}
			name = split
		}
		labels := strings.Split(strings.ToLower(name), ".")
		if strings.Join(labels, ".") == "app.example" {
			return
		}
		count := len(labels)
		if count < 3 || labels[count-2] != "tenants" || labels[count-1] != "example" {
			t.Fatalf("Host %q admitted", host)
		}
		for _, prefix := range labels[:count-2] {
			if !label.MatchString(prefix) {
				t.Fatalf("Host %q admitted with label %q", host, prefix)
			}
		}
	})
}
