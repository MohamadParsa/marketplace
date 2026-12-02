package localcache

import (
	"context"
	"testing"
	"time"
)

func TestStoreBoundsMemoryAndEvictsLeastRecentlyUsed(t *testing.T) {
	ctx := context.Background()
	cache := New(6, 3)
	for _, key := range []string{"a", "b"} {
		if err := cache.Set(ctx, key, []byte("12"), time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := cache.Get(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if err := cache.Set(ctx, "c", []byte("34"), time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Get(ctx, "b"); err != errMiss {
		t.Fatalf("evicted item lookup returned %v", err)
	}
	if value, err := cache.Get(ctx, "a"); err != nil || string(value) != "12" {
		t.Fatalf("recent item lookup returned %q, %v", value, err)
	}
	if err := cache.Set(ctx, "a", []byte("overwrite"), time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Get(ctx, "a"); err != errMiss {
		t.Fatalf("oversized replacement lookup returned %v", err)
	}
}
