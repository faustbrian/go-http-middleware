package responselimit_test

import (
	"bytes"
	"errors"
	"math"
	"net/http"
	"testing"

	"github.com/faustbrian/go-http-middleware/v2/responselimit"
)

func TestNewRejectsInvalidLimits(t *testing.T) {
	for _, limit := range []int64{math.MinInt64, -1, 0, 16<<20 + 1, math.MaxInt64} {
		b, err := responselimit.New(limit)
		var config *responselimit.ConfigError
		if b != nil || !errors.Is(err, responselimit.ErrInvalidPolicy) || !errors.As(err, &config) {
			t.Fatalf("New(%d) = (%v, %v), want nil and a configuration error", limit, b, err)
		}
		if config.Field != "maximum bytes" || err.Error() != "responselimit: invalid maximum bytes" {
			t.Fatalf("unexpected limit diagnostic: %v (%q)", err, config.Field)
		}
	}
}

func newBuffer(t *testing.T, limit int64) *responselimit.Buffer {
	t.Helper()
	b, err := responselimit.New(limit)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCapture(t *testing.T) {
	b := newBuffer(t, 16<<20)
	if b.Status() != http.StatusOK || len(b.Bytes()) != 0 || b.Overflowed() {
		t.Fatal("empty capture must default to 200 with no payload or overflow")
	}
	b.Header().Set("X-Entry", "original")
	var w http.ResponseWriter = b
	if err := http.NewResponseController(w).Flush(); !errors.Is(err, http.ErrNotSupported) {
		t.Fatalf("flush error = %v, want unsupported", err)
	}
	if w.Header().Get("X-Entry") != "original" {
		t.Fatal("handler did not receive caller headers")
	}
	w.WriteHeader(http.StatusCreated)
	w.WriteHeader(http.StatusAccepted)
	payload := []byte("body")
	if n, err := w.Write(payload); n != len(payload) || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
	payload[0] = 'x'
	w.Header().Set("X-Entry", "late")
	if b.Status() != http.StatusCreated || string(b.Bytes()) != "body" || b.Header().Get("X-Entry") != "late" {
		t.Fatalf("capture = %d %q %v", b.Status(), b.Bytes(), b.Header())
	}
	if newBuffer(t, 1).Header().Get("X-Entry") != "" {
		t.Fatal("header shared between requests")
	}
}

func TestFirstWriteSelectsOK(t *testing.T) {
	for _, p := range [][]byte{nil, []byte("x"), []byte("xx")} {
		b := newBuffer(t, 1)
		n, err := b.Write(p)
		if len(p) > 1 {
			if n != 0 || !errors.Is(err, responselimit.ErrResponseTooLarge) || !b.Overflowed() || len(b.Bytes()) != 0 {
				t.Fatalf("oversized first write = (%d, %v), retained %q", n, err, b.Bytes())
			}
		} else if n != len(p) || err != nil || b.Overflowed() || !bytes.Equal(b.Bytes(), p) {
			t.Fatalf("write %q = (%d, %v), retained %q", p, n, err, b.Bytes())
		}
		b.WriteHeader(http.StatusAccepted)
		if b.Status() != http.StatusOK {
			t.Fatalf("status after Write(%q) = %d", p, b.Status())
		}
	}
}

func TestFirstInformationalStatusIsCapturedNotRelayed(t *testing.T) {
	b := newBuffer(t, 1)
	b.WriteHeader(http.StatusEarlyHints)
	b.WriteHeader(http.StatusOK)
	if b.Status() != http.StatusEarlyHints {
		t.Fatalf("first status lost: %d", b.Status())
	}
}

func TestOverflowRejectsWholeChunkAndRemainsObservable(t *testing.T) {
	b := newBuffer(t, 4)
	b.WriteHeader(http.StatusUnauthorized)
	if n, err := b.Write([]byte("ab")); n != 2 || err != nil {
		t.Fatalf("prefix write = %d, %v", n, err)
	}
	if n, err := b.Write([]byte("cde")); n != 0 || !errors.Is(err, responselimit.ErrResponseTooLarge) {
		t.Fatalf("overflow write = %d, %v", n, err)
	}
	if !b.Overflowed() || string(b.Bytes()) != "ab" {
		t.Fatalf("overflow = %v, retained %q", b.Overflowed(), b.Bytes())
	}
	if n, err := b.Write([]byte("xy")); n != 2 || err != nil {
		t.Fatalf("fitting write after overflow = %d, %v", n, err)
	}
	if !b.Overflowed() || string(b.Bytes()) != "abxy" || b.Status() != http.StatusUnauthorized {
		t.Fatalf("overflow = %v, retained %d %q", b.Overflowed(), b.Status(), b.Bytes())
	}
}

func TestZeroValueRejectsNonemptyBody(t *testing.T) {
	var b responselimit.Buffer
	b.Header().Set("X-Entry", "ok")
	if n, err := b.Write([]byte("x")); n != 0 || !errors.Is(err, responselimit.ErrResponseTooLarge) || !b.Overflowed() {
		t.Fatalf("zero value write = %d, %v", n, err)
	}
}

func TestInvalidStatusPanics(t *testing.T) {
	for _, code := range []int{99, 1000} {
		b := newBuffer(t, 1)
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("WriteHeader(%d) did not panic", code)
				}
			}()
			b.WriteHeader(code)
		}()
		b.WriteHeader(http.StatusCreated)
		if b.Status() != http.StatusCreated {
			t.Fatalf("invalid code %d changed recorded status", code)
		}
	}
}

func FuzzSplitWrites(f *testing.F) {
	f.Add([]byte("body"), uint16(2), uint16(3))
	f.Add([]byte("large"), uint16(4), uint16(0))
	f.Add([]byte("small"), uint16(1), uint16(4))
	f.Fuzz(func(t *testing.T, body []byte, split, rawLimit uint16) {
		limit := int(rawLimit) + 1
		b := newBuffer(t, int64(limit))
		at := min(int(split), len(body))
		var accepted []byte
		for _, chunk := range [][]byte{body[:at], body[at:]} {
			n, err := b.Write(chunk)
			if len(accepted)+len(chunk) > limit {
				if n != 0 || !errors.Is(err, responselimit.ErrResponseTooLarge) {
					t.Fatalf("oversized write = %d, %v", n, err)
				}
			} else {
				if n != len(chunk) || err != nil {
					t.Fatalf("fitting write = %d, %v", n, err)
				}
				accepted = append(accepted, chunk...)
			}
		}
		if !bytes.Equal(b.Bytes(), accepted) || b.Overflowed() != (len(body) > limit) {
			t.Fatalf("limit %d split %d of %d: captured %d, overflow = %v", limit, at, len(body), len(b.Bytes()), b.Overflowed())
		}
	})
}
