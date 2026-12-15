package boundedcache

import "testing"

func TestCacheEvictsOldestInsertedEntry(t *testing.T) {
	cache := New[string, int](2, nil)
	cache.Put("a", 1)
	cache.Put("b", 2)
	cache.Put("c", 3)

	if _, ok := cache.Get("a"); ok {
		t.Fatal("oldest entry was not evicted")
	}
	if value, ok := cache.Get("b"); !ok || value != 2 {
		t.Fatalf("middle entry = %d, %t; want 2, true", value, ok)
	}
	if value, ok := cache.Get("c"); !ok || value != 3 {
		t.Fatalf("newest entry = %d, %t; want 3, true", value, ok)
	}
	if cache.Len() != 2 {
		t.Fatalf("len = %d; want 2", cache.Len())
	}
}

func TestCacheKeepsEntryOrderOnReplace(t *testing.T) {
	cache := New[string, int](2, nil)
	cache.Put("a", 1)
	cache.Put("b", 2)
	// Replacing a value must not move it to the newest position, so adding a
	// third key still evicts "a".
	cache.Put("a", 10)
	cache.Put("c", 3)

	if _, ok := cache.Get("a"); ok {
		t.Fatal("replaced entry escaped eviction")
	}
	if value, ok := cache.Get("b"); !ok || value != 2 {
		t.Fatalf("kept entry = %d, %t; want 2, true", value, ok)
	}
	if value, ok := cache.Get("c"); !ok || value != 3 {
		t.Fatalf("new entry = %d, %t; want 3, true", value, ok)
	}
}

func TestCacheRemovesAndClears(t *testing.T) {
	var released []string
	cache := New[string, int](3, func(key string, _ int) {
		released = append(released, key)
	})
	cache.Put("a", 1)
	cache.Put("b", 2)

	if !cache.Remove("a") {
		t.Fatal("remove reported a missing key")
	}
	if cache.Remove("a") {
		t.Fatal("second remove reported the key as present")
	}
	if _, ok := cache.Get("a"); ok {
		t.Fatal("removed entry is still cached")
	}
	cache.Clear()
	if cache.Len() != 0 {
		t.Fatalf("len after clear = %d; want 0", cache.Len())
	}
	if _, ok := cache.Get("b"); ok {
		t.Fatal("cleared entry is still cached")
	}
	want := []string{"a", "b"}
	if len(released) != len(want) {
		t.Fatalf("released = %v; want %v", released, want)
	}
	for index, key := range want {
		if released[index] != key {
			t.Fatalf("released = %v; want %v", released, want)
		}
	}
}

func TestCacheReleasesReplacedValue(t *testing.T) {
	var released []int
	cache := New[string, int](2, func(_ string, value int) {
		released = append(released, value)
	})
	cache.Put("a", 1)
	cache.Put("a", 2)
	if len(released) != 1 || released[0] != 1 {
		t.Fatalf("released = %v; want [1]", released)
	}
	if value, _ := cache.Get("a"); value != 2 {
		t.Fatalf("value = %d; want 2", value)
	}
}

func TestCacheWithoutLimitKeepsEveryEntry(t *testing.T) {
	cache := New[string, int](0, nil)
	for index := range 10 {
		cache.Put(string(rune('a'+index)), index)
	}
	if cache.Len() != 10 {
		t.Fatalf("len = %d; want 10", cache.Len())
	}
}

func TestCacheCachesNilValues(t *testing.T) {
	cache := New[string, *int](1, nil)
	cache.Put("missing", nil)
	value, ok := cache.Get("missing")
	if !ok || value != nil {
		t.Fatalf("cached nil = %v, %t; want <nil>, true", value, ok)
	}
}
