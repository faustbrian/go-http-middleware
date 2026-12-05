package observe

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestConfigurationAndOutcomeTruthTable(t *testing.T) {
	t.Parallel()
	_, err := New(Policy{})
	var configuration *ConfigError
	if !errors.As(err, &configuration) || !errors.Is(err, ErrInvalidPolicy) || configuration.Error() == "" {
		t.Fatalf("New() error = %v", err)
	}
	for _, tc := range []struct {
		status   int
		canceled bool
		want     Outcome
	}{{200, false, Success}, {399, false, Success}, {400, false, ClientError}, {499, false, ClientError}, {500, false, ServerError}, {200, true, Canceled}} {
		ctx := context.Background()
		if tc.canceled {
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			cancel()
		}
		if got := outcome(ctx, tc.status); got != tc.want {
			t.Fatalf("outcome(%d, %v) = %s", tc.status, tc.canceled, got)
		}
	}
}

func TestDefaultClockImplicitStatusAndBoundedMetadata(t *testing.T) {
	t.Parallel()
	var event Event
	middleware, err := New(Policy{Observer: func(_ context.Context, value Event) { event = value }, Route: func(*http.Request) string { return string(make([]byte, 129)) }, ClientClass: func(*http.Request) string { return string(make([]byte, 65)) }})
	if err != nil {
		t.Fatal(err)
	}
	middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if event.Status != http.StatusOK || event.Duration < 0 || len(event.Route) != 128 || len(event.ClientClass) != 64 {
		t.Fatalf("event = %+v", event)
	}
}

func TestUncommonMethodAndProtocolUseBoundedClasses(t *testing.T) {
	t.Parallel()
	var event Event
	middleware, err := New(Policy{Observer: func(_ context.Context, value Event) { event = value }})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("TENANT-"+strings.Repeat("A", 1024), "/", nil)
	request.Proto = "HTTP/" + strings.Repeat("9", 1024)
	middleware(http.NotFoundHandler()).ServeHTTP(httptest.NewRecorder(), request)
	if event.Method != "OTHER" || event.Proto != "OTHER" {
		t.Fatalf("event = %+v", event)
	}
}

func TestBackwardInjectedClockClampsDuration(t *testing.T) {
	t.Parallel()
	times := []time.Time{time.Unix(2, 0), time.Unix(1, 0)}
	var event Event
	middleware, err := New(Policy{
		Now: func() time.Time {
			value := times[0]
			times = times[1:]
			return value
		},
		Observer: func(_ context.Context, value Event) { event = value },
	})
	if err != nil {
		t.Fatal(err)
	}
	middleware(http.NotFoundHandler()).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if event.Duration != 0 {
		t.Fatalf("duration = %s", event.Duration)
	}
}

func TestRouteMetadataIsExtractedAfterRouting(t *testing.T) {
	t.Parallel()
	var event Event
	middleware, err := New(Policy{
		Route:    func(request *http.Request) string { return request.Pattern },
		Observer: func(_ context.Context, value Event) { event = value },
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /users/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	middleware(mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/users/42", nil))
	if event.Route != "GET /users/{id}" {
		t.Fatalf("route = %q", event.Route)
	}
}

func TestMetadataExtractorPanicIsContained(t *testing.T) {
	t.Parallel()
	var event Event
	middleware, err := New(Policy{
		Route:       func(*http.Request) string { panic("route") },
		ClientClass: func(*http.Request) string { panic("client") },
		Observer:    func(_ context.Context, value Event) { event = value },
	})
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	if recorder.Code != http.StatusNoContent || event.Route != "" || event.ClientClass != "" {
		t.Fatalf("response = %d, event = %+v", recorder.Code, event)
	}
}

func TestObserverPanicPolicy(t *testing.T) {
	t.Parallel()
	middleware, err := New(Policy{Observer: func(context.Context, Event) { panic("observer") }, Now: func() time.Time { return time.Unix(0, 0) }, RepanicObserver: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("observer panic was not propagated")
		}
	}()
	middleware(http.NotFoundHandler()).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestBoundedNeverSplitsUTF8Characters(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, value, want string
		maximum           int
	}{
		{name: "short", value: "aé", maximum: 8, want: "aé"},
		{name: "ascii", value: "abcdef", maximum: 4, want: "abcd"},
		{name: "boundary", value: "abé", maximum: 4, want: "abé"},
		{name: "two byte", value: "abcé", maximum: 4, want: "abc"},
		{name: "three byte", value: "ab€", maximum: 4, want: "ab"},
		{name: "four byte", value: "a😀b", maximum: 4, want: "a"},
		{name: "replacement character", value: "a�b", maximum: 3, want: "a"},
		{name: "invalid lead byte", value: "abc\xffd", maximum: 4, want: "abc\xff"},
		{name: "stray continuation", value: "abc\x80\x80", maximum: 4, want: "abc\x80"},
		{name: "truncated character", value: "ab\xe2\x82z", maximum: 4, want: "ab\xe2\x82"},
		{name: "all continuation", value: "\x80\x80\x80\x80\x80", maximum: 4, want: "\x80\x80\x80\x80"},
		{name: "three byte after first", value: "abc€", maximum: 4, want: "abc"},
		{name: "four byte after first", value: "abc😀", maximum: 4, want: "abc"},
		{name: "four byte after second", value: "ab😀", maximum: 4, want: "ab"},
		{name: "surrogate across cut", value: "ab\xed\xa0\x80", maximum: 4, want: "ab\xed\xa0"},
		{name: "overlong across cut", value: "abc\xc0\x80", maximum: 4, want: "abc\xc0"},
		{name: "tiny limit", value: "€", maximum: 1, want: ""},
		{name: "tiny limit invalid", value: "\x80\x80", maximum: 1, want: "\x80"},
		{name: "zero limit", value: "abc", maximum: 0, want: ""},
	} {
		if got := bounded(tc.value, tc.maximum); got != tc.want {
			t.Errorf("%s: bounded(%q, %d) = %q, want %q", tc.name, tc.value, tc.maximum, got, tc.want)
		}
	}
}

func FuzzBoundedKeepsValidUTF8Valid(f *testing.F) {
	for _, seed := range []string{"", "abc", "ab€", "a😀b", "é"} {
		f.Add(seed, 4)
	}
	f.Fuzz(func(t *testing.T, value string, maximum int) {
		if maximum < 0 || maximum > 1024 || !utf8.ValidString(value) {
			t.Skip()
		}
		got := bounded(value, maximum)
		if !strings.HasPrefix(value, got) || !utf8.ValidString(got) || len(got) > maximum {
			t.Fatalf("bounded(%q, %d) = %q", value, maximum, got)
		}
		if len(value) > maximum && len(got) <= maximum - utf8.UTFMax {
			t.Fatalf("bounded(%q, %d) = %q cut more than one character", value, maximum, got)
		}
	})
}

func TestRouteAndClientClassKeepUTF8Valid(t *testing.T) {
	t.Parallel()
	var event Event
	// The 128- and 64-byte limits fall in the middle of the three-byte euro sign.
	route := strings.Repeat("r", 127) + "€tail"
	client := strings.Repeat("c", 63) + "€tail"
	middleware, err := New(Policy{Observer: func(_ context.Context, value Event) { event = value }, ClientClass: func(*http.Request) string { return client }})
	if err != nil {
		t.Fatal(err)
	}
	middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if !RecordRoute(r, route) {
			t.Fatal("route was not recorded")
		}
	})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if event.Route != strings.Repeat("r", 127) || !utf8.ValidString(event.Route) {
		t.Fatalf("route = %q", event.Route)
	}
	if event.ClientClass != strings.Repeat("c", 63) || !utf8.ValidString(event.ClientClass) {
		t.Fatalf("client class = %q", event.ClientClass)
	}
	middleware, err = New(Policy{Observer: func(_ context.Context, value Event) { event = value }, Route: func(*http.Request) string { return route }})
	if err != nil {
		t.Fatal(err)
	}
	middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if event.Route != strings.Repeat("r", 127) || !utf8.ValidString(event.Route) {
		t.Fatalf("extracted route = %q", event.Route)
	}
}
