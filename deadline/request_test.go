package deadline_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/faustbrian/go-http-middleware/v2/deadline"
)

func TestRequestTimeoutRange(t *testing.T) {
	t.Parallel()

	for _, timeout := range []time.Duration{-1, 0} {
		middleware, err := deadline.NewRequest(timeout)
		var config *deadline.ConfigError
		if middleware != nil || !errors.Is(err, deadline.ErrInvalidPolicy) || !errors.As(err, &config) || config.Field != "timeout" {
			t.Fatalf("NewRequest(%v) should reject a nonpositive timeout, got %v", timeout, err)
		}
	}

	synctest.Test(t, func(t *testing.T) {
		for _, timeout := range []time.Duration{1, 24*time.Hour + 1, 1<<63 - 1} {
			middleware, err := deadline.NewRequest(timeout)
			if err != nil {
				t.Fatalf("NewRequest(%v): %v", timeout, err)
			}
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			writer := httptest.NewRecorder()
			want := time.Now().Add(timeout)
			var child context.Context
			middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				child = r.Context()
				got, ok := child.Deadline()
				if !ok || !got.Equal(want) || child.Err() != nil || w != writer {
					t.Fatalf("expected original writer and active deadline %v, got %v", want, got)
				}
			})).ServeHTTP(writer, req)
			if child == nil || !errors.Is(child.Err(), context.Canceled) {
				t.Fatal("expected a canceled child after handler return")
			}
		}
	})
}

func TestRequestWaitsForHandlerAndPropagatesPanic(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		middleware, err := deadline.NewRequest(48 * time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		parent, cancel := context.WithTimeout(t.Context(), time.Hour)
		defer cancel()
		req := httptest.NewRequestWithContext(parent, http.MethodGet, "/", nil)
		writer := httptest.NewRecorder()
		defer func() {
			if recover() != req || writer.Code != http.StatusCreated {
				t.Fatal("expected downstream write and original panic after parent deadline")
			}
		}()
		middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
			if !errors.Is(r.Context().Err(), context.DeadlineExceeded) || parent.Err() == nil {
				t.Fatal("expected parent deadline")
			}
			w.WriteHeader(http.StatusCreated)
			panic(req)
		})).ServeHTTP(writer, req)
	})
}
