package trustedhost_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/faustbrian/go-http-middleware/v2/trustedhost"
)

func TestUnlistedHostsAreRejected(t *testing.T) {
	t.Parallel()

	middleware, err := trustedhost.New(trustedhost.Policy{Hosts: []string{
		"app.example", "admin.example:8443", "*.tenants.example", "127.0.0.1", "[2001:DB8::1]:8080", "bücher.example",
	}})
	if err != nil {
		t.Fatal(err)
	}
	const (
		pass      = http.StatusAccepted
		unlisted  = http.StatusMisdirectedRequest
		malformed = http.StatusBadRequest
	)
	for _, tc := range []struct {
		host string
		want int
	}{
		{"app.example", pass},
		{"APP.Example", pass},
		{"app.example:8080", pass},
		{"admin.example:8443", pass},
		{"admin.example:08443", pass},
		{"a.tenants.example", pass},
		{"a.b.tenants.example:9000", pass},
		{"x-1.tenants.example", pass},
		{"127.0.0.1", pass},
		{"127.0.0.1:3000", pass},
		{"[2001:db8::1]:8080", pass},
		{"[2001:0db8:0::1]:8080", pass},
		{"xn--bcher-kva.example", pass},
		{"evil.example", unlisted},
		{"app.example.evil.example", unlisted},
		{"evilapp.example", unlisted},
		{"app.example.", unlisted},
		{"admin.example", unlisted},
		{"admin.example:443", unlisted},
		{"tenants.example", unlisted},
		{"atenants.example", unlisted},
		{"127.0.0.2", unlisted},
		{"[2001:db8::1]", unlisted},
		{"[2001:db8::1]:8081", unlisted},
		{"", malformed},
		{".tenants.example", malformed},
		{"..tenants.example", malformed},
		{"*.tenants.example", malformed},
		{"x'(=).tenants.example", malformed},
		{"a_b.tenants.example", malformed},
		{strings.Repeat("a", 64) + ".tenants.example", malformed},
		{strings.Repeat("a.", 120) + "tenants.example", malformed},
		{"app..example", malformed},
		{"[2001:db8::1", malformed},
		{"[127.0.0.1]", malformed},
		{"app.example:", malformed},
		{"app.example:0", malformed},
		{"app.example:99999", malformed},
		{"app.example:http", malformed},
	} {
		called := false
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = tc.host
		recorder := httptest.NewRecorder()
		middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusAccepted)
		})).ServeHTTP(recorder, req)
		if called != (tc.want == pass) || recorder.Code != tc.want {
			t.Fatalf("Host %q: status=%d called=%v; want status=%d", tc.host, recorder.Code, called, tc.want)
		}
		wantBody := map[int]string{unlisted: "unrecognized host\n", malformed: "invalid host\n"}[tc.want]
		if tc.want != pass && (recorder.Body.String() != wantBody || recorder.Header().Get("Cache-Control") != "no-store") {
			t.Fatalf("Host %q: body=%q headers=%v", tc.host, recorder.Body.String(), recorder.Header())
		}
	}
}

func TestHostHeaderOverRealServerIsChecked(t *testing.T) {
	t.Parallel()

	middleware, err := trustedhost.New(trustedhost.Policy{Hosts: []string{"app.example"}})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))
	defer server.Close()
	for host, want := range map[string]int{"app.example": http.StatusNoContent, "evil.example": http.StatusMisdirectedRequest} {
		req, err := http.NewRequest(http.MethodGet, server.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		response, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != want {
			t.Fatalf("Host %q: status=%d, want %d", host, response.StatusCode, want)
		}
	}
}

func TestInvalidPolicyIsRejected(t *testing.T) {
	t.Parallel()

	tooMany := make([]string, 257)
	for index := range tooMany {
		tooMany[index] = "app.example"
	}
	for _, hosts := range [][]string{
		nil, tooMany, {""}, {"*."}, {"*.com"}, {"*.[::1]"}, {"*.*.example"}, {"app.*.example"}, {"::1"}, {"[::1"},
		{"[::1]x"}, {"[::1]:"}, {"a_b.example"}, {"app.example."}, {"*.a..example"}, {strings.Repeat("a", 64) + ".example"}, {"[127.0.0.1]"}, {"[fe80::1%en0]"}, {"app.example:"}, {":8080"}, {"app.example:0"},
		{"app.example:65536"}, {"app.example:http"}, {"app\u200d.example"}, {strings.Repeat("a", 300) + ".example"},
	} {
		middleware, err := trustedhost.New(trustedhost.Policy{Hosts: hosts})
		var configuration *trustedhost.ConfigError
		if middleware != nil || !errors.As(err, &configuration) || !errors.Is(err, trustedhost.ErrInvalidPolicy) || configuration.Error() == "" {
			t.Fatalf("New(%q) error = %v", hosts, err)
		}
	}
}
