package main

import (
	"errors"
	"testing"
)

func TestReleaseOutsideRange(t *testing.T) {
	alloc := NewAllocator(9000, 9001)
	if err := alloc.Release(8999); !errors.Is(err, ErrOutOfRange) {
		t.Fatalf("got %v", err)
	}
}
