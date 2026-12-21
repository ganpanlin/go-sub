package cache

import (
	"sync"
	"testing"
	"time"
)

func TestSetAndGet(t *testing.T) {
	Set("key1", "value1", 1*time.Minute)

	val, found := Get("key1")
	if !found {
		t.Fatal("expected to find key1")
	}
	if val != "value1" {
		t.Fatalf("expected 'value1', got '%v'", val)
	}
}

func TestGetNotFound(t *testing.T) {
	_, found := Get("nonexistent")
	if found {
		t.Fatal("expected not to find nonexistent key")
	}
}

func TestExpiration(t *testing.T) {
	Set("expire-me", "data", 50*time.Millisecond)
	time.Sleep(100 * time.Millisecond)

	_, found := Get("expire-me")
	if found {
		t.Fatal("expected expired key to be removed")
	}
}

func TestDelete(t *testing.T) {
	Set("del-me", "data", 1*time.Minute)
	Delete("del-me")

	_, found := Get("del-me")
	if found {
		t.Fatal("expected deleted key to be gone")
	}
}

func TestDeleteByPrefix(t *testing.T) {
	Set("prefix:aaa", 1, 1*time.Minute)
	Set("prefix:bbb", 2, 1*time.Minute)
	Set("other:ccc", 3, 1*time.Minute)

	DeleteByPrefix("prefix:")

	_, found := Get("prefix:aaa")
	if found {
		t.Fatal("prefix:aaa should be deleted")
	}
	_, found = Get("prefix:bbb")
	if found {
		t.Fatal("prefix:bbb should be deleted")
	}
	val, found := Get("other:ccc")
	if !found || val != 3 {
		t.Fatal("other:ccc should still exist")
	}
}

func TestConcurrentAccess(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			Set("concurrent", i, 1*time.Minute)
		}(i)
		go func() {
			defer wg.Done()
			Get("concurrent")
		}()
	}
	wg.Wait()
}
