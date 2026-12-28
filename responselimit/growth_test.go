package responselimit

import "testing"

// The API's read-only byte view hides spare capacity, so check the retained
// allocation here. The configured maximum must not be reserved up front.
func TestBodyStorageGrowsWithinLimit(t *testing.T) {
	const limit = 4097
	b, err := New(limit)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{1, 2048, 2048} {
		if n, err := b.Write(make([]byte, size)); err != nil || n != size {
			t.Fatalf("Write(%d bytes) = %d, %v", size, n, err)
		}
		if cap(b.body) > limit || (len(b.body) == 1 && cap(b.body) == limit) {
			t.Fatalf("retained capacity = %d after %d bytes", cap(b.body), len(b.body))
		}
	}
}
