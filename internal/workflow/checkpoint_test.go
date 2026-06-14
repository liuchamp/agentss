package workflow

import (
	"context"
	"testing"
)

func TestInMemoryCheckPointStore_GetSet(t *testing.T) {
	s := NewInMemoryCheckPointStore()
	ctx := context.Background()

	// Set
	err := s.Set(ctx, "key1", []byte("value1"))
	if err != nil {
		t.Fatalf("Set failed: %v", err)
	}

	// Get
	val, ok, err := s.Get(ctx, "key1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if !ok {
		t.Fatal("expected ok=true for existing key")
	}
	if string(val) != "value1" {
		t.Errorf("expected 'value1', got '%s'", string(val))
	}
}

func TestInMemoryCheckPointStore_GetMissing(t *testing.T) {
	s := NewInMemoryCheckPointStore()
	_, ok, err := s.Get(context.Background(), "nonexistent")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if ok {
		t.Error("expected ok=false for missing key")
	}
}

func TestInMemoryCheckPointStore_Delete(t *testing.T) {
	s := NewInMemoryCheckPointStore()
	ctx := context.Background()

	_ = s.Set(ctx, "k", []byte("v"))
	_ = s.Delete(ctx, "k")

	_, ok, _ := s.Get(ctx, "k")
	if ok {
		t.Error("expected key to be deleted")
	}
}

func TestInMemoryCheckPointStore_Keys(t *testing.T) {
	s := NewInMemoryCheckPointStore()
	ctx := context.Background()

	_ = s.Set(ctx, "a", []byte("1"))
	_ = s.Set(ctx, "b", []byte("2"))

	keys := s.Keys()
	if len(keys) != 2 {
		t.Fatalf("expected 2 keys, got %d", len(keys))
	}
}

func TestInMemoryCheckPointStore_Overwrite(t *testing.T) {
	s := NewInMemoryCheckPointStore()
	ctx := context.Background()

	_ = s.Set(ctx, "k", []byte("first"))
	_ = s.Set(ctx, "k", []byte("second"))

	val, _, _ := s.Get(ctx, "k")
	if string(val) != "second" {
		t.Errorf("expected 'second', got '%s'", string(val))
	}
}

func TestInMemoryCheckPointStore_Concurrent(t *testing.T) {
	s := NewInMemoryCheckPointStore()
	ctx := context.Background()

	for i := 0; i < 10; i++ {
		go func(i int) {
			key := string(rune('a' + i))
			_ = s.Set(ctx, key, []byte(key))
		}(i)
	}

	keys := s.Keys()
	_ = keys // should not panic
}
