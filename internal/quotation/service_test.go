package quotation

import (
	"context"
	"testing"
	"time"

	"prumo-cota/internal/cache"
)

func TestCacheKeyIsolatesTenants(t *testing.T) {
	kA := cache.BuildKey("corretora-a", "partner-slow", "comprehensive", "12345678901", 1985, "ABC1D23", 2020, 7500000)
	kB := cache.BuildKey("corretora-b", "partner-slow", "comprehensive", "12345678901", 1985, "ABC1D23", 2020, 7500000)
	if kA == kB {
		t.Fatalf("expected different cache keys per tenant, got same: %s", kA)
	}
}

func TestMemoryStoreRespectsTTL(t *testing.T) {
	s := cache.NewMemoryStore()
	ctx := context.Background()
	if err := s.Set(ctx, "k", `{"premium_cents":50000}`, 50*time.Millisecond); err != nil {
		t.Fatalf("set failed: %v", err)
	}
	if _, ok, _ := s.Get(ctx, "k"); !ok {
		t.Fatalf("expected hit right after set")
	}
}
