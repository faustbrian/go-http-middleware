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
	for _, tc := range []struct {
		host string
		pass bool
	}{
		{"app.example", true},
		{"APP.Example", true},
		{"app.example:8080", true},
		{"admin.example:8443", true},
		{"admin.example:08443", true},
		{"a.tenants.example", true},
		{"a.b.tenants.example:9000", true},
		{"127.0.0.1", true},
		{"127.0.0.1:3000", true},
		{"[2001:db8::1]:8080", true},
		{"[2001:0db8:0::1]:8080", true},
		{"xn--bcher-kva.example", true},
		{"", false},
		{"evil.example", false},
		{"app.example.evil.example", false},
		{"evilapp.example", false},
		{"app.example.", false},
		{"admin.example", false},
		{"admin.example:443", false},
		{"tenants.example", false},
		{".tenants.example", false},
		{"atenants.example", false},
		{"127.0.0.2", false},
		{"[2001:db8::1]", false},
		{"[2001:db8::1]:8081", false},
		{"[2001:db8::1", false},
		{"[127.0.0.1]", false},
		{"app.example:", false},
		{"app.example:0", false},
		{"app.example:99999", false},
		{"app.example:http", false},
	} {
		called := false
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = tc.host
		recorder := httptest.NewRecorder()
		middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusAccepted)
		})).ServeHTTP(recorder, req)
		wantStatus := http.StatusMisdirectedRequest
		if tc.pass {
			wantStatus = http.StatusAccepted
		}
		if called != tc.pass || recorder.Code != wantStatus {
			t.Fatalf("Host %q: status=%d called=%v; want status=%d", tc.host, recorder.Code, called, wantStatus)
		}
		if !tc.pass && (recorder.Body.String() != "unrecognized host\n" || recorder.Header().Get("Cache-Control") != "no-store") {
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
		{"[::1]x"}, {"[::1]:"}, {"[127.0.0.1]"}, {"[fe80::1%en0]"}, {"app.example:"}, {":8080"}, {"app.example:0"},
		{"app.example:65536"}, {"app.example:http"}, {"app\u200d.example"}, {strings.Repeat("a", 300) + ".example"},
	} {
		middleware, err := trustedhost.New(trustedhost.Policy{Hosts: hosts})
		var configuration *trustedhost.ConfigError
		if middleware != nil || !errors.As(err, &configuration) || !errors.Is(err, trustedhost.ErrInvalidPolicy) || configuration.Error() == "" {
			t.Fatalf("New(%q) error = %v", hosts, err)
		}
	}
}
