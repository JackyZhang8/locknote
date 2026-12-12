package notes

import (
	"bytes"
	"context"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSearchMemorySoak(t *testing.T) {
	var duration time.Duration
	if value := os.Getenv("LOCKNOTE_SOAK_DURATION"); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed <= 0 {
			t.Fatalf("invalid LOCKNOTE_SOAK_DURATION: %q", value)
		}
		duration = parsed
	}
	service := newTestNotesService(t)
	key := bytes.Clone(service.masterKey)
	defer clear(key)
	oldLimit := maxContentCacheEntries
	maxContentCacheEntries = 16
	t.Cleanup(func() { maxContentCacheEntries = oldLimit })
	const count = 40
	for range count {
		if _, err := service.Create("sample", strings.Repeat("searchable", 512)); err != nil {
			t.Fatal(err)
		}
	}
	heap := func() uint64 {
		runtime.GC()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		return stats.HeapAlloc
	}
	var baseline uint64
	start := time.Now()
	cycles := 0
	for cycles < 4 || time.Since(start) < duration {
		results, err := service.Search("searchable")
		if err != nil || len(results) != count {
			t.Fatalf("results=%d error=%v", len(results), err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		_, err = service.searchBatches(ctx, "sample", 8, func(int, int, []*Note) { cancel() })
		cancel()
		if err != context.Canceled {
			t.Fatalf("cancel: %v", err)
		}
		if len(service.contentCache) != maxContentCacheEntries || service.cacheOrder.Len() != len(service.contentCache) || service.cacheBytes > maxContentCacheBytes {
			t.Fatalf("cache entries=%d order=%d bytes=%d", len(service.contentCache), service.cacheOrder.Len(), service.cacheBytes)
		}
		service.SetMasterKey(nil)
		if len(service.contentCache) != 0 || service.cacheOrder.Len() != 0 || service.cacheBytes != 0 || service.masterKey != nil {
			t.Fatal("lock retained cache or key")
		}
		service.SetMasterKey(key)
		cycles++
		if cycles == 2 {
			baseline = heap()
		}
	}
	end := heap()
	t.Logf("cycles=%d elapsed=%s post-GC heap bytes: warm=%d end=%d", cycles, time.Since(start), baseline, end)
	if duration > 0 && end > baseline+16<<20 {
		t.Fatal("retained heap grew by more than 16 MiB")
	}
}
