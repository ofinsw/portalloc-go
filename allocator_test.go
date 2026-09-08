package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseRange(t *testing.T) {
	start, end, err := ParseRange("9000-9100")
	if err != nil {
		t.Fatalf("ParseRange: %v", err)
	}
	if start != 9000 || end != 9100 {
		t.Fatalf("got %d-%d", start, end)
	}
	if _, _, err := ParseRange("9100-9000"); err == nil {
		t.Fatal("expected reversed range error")
	}
	if _, _, err := ParseRange("0-10"); err == nil {
		t.Fatal("expected low port error")
	}
}

func TestAllocateSkipsReserved(t *testing.T) {
	now := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	alloc := NewAllocator(9000, 9002)
	alloc.now = func() time.Time { return now }

	first, err := alloc.Allocate(time.Minute)
	if err != nil {
		t.Fatalf("first allocate: %v", err)
	}
	second, err := alloc.Allocate(time.Minute)
	if err != nil {
		t.Fatalf("second allocate: %v", err)
	}
	if first.Port == second.Port {
		t.Fatalf("duplicate port %d", first.Port)
	}
	if err := alloc.Release(first.Port); err != nil {
		t.Fatalf("release: %v", err)
	}
	third, err := alloc.Allocate(time.Minute)
	if err != nil {
		t.Fatalf("third allocate: %v", err)
	}
	if third.Port != first.Port {
		t.Fatalf("released port not reused: got %d want %d", third.Port, first.Port)
	}
}

func TestExpiredLeasesAreReused(t *testing.T) {
	now := time.Date(2024, 2, 3, 4, 5, 6, 0, time.UTC)
	alloc := NewAllocator(9000, 9000)
	alloc.now = func() time.Time { return now }

	first, err := alloc.Allocate(time.Minute)
	if err != nil {
		t.Fatalf("allocate: %v", err)
	}
	now = now.Add(2 * time.Minute)
	second, err := alloc.Allocate(time.Minute)
	if err != nil {
		t.Fatalf("allocate after expiry: %v", err)
	}
	if second.Port != first.Port {
		t.Fatalf("got %d want %d", second.Port, first.Port)
	}
}

func TestReleaseMissingLease(t *testing.T) {
	alloc := NewAllocator(9000, 9001)
	if err := alloc.Release(9000); !errors.Is(err, ErrNoLease) {
		t.Fatalf("got %v", err)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	fixed := time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "leases.state")
	alloc := NewAllocator(9000, 9005)
	alloc.now = func() time.Time { return fixed }
	if _, err := alloc.Allocate(time.Hour); err != nil {
		t.Fatalf("allocate: %v", err)
	}
	if err := alloc.Save(path); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := LoadAllocator(path, 9000, 9005, func() time.Time { return fixed })
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	reservations := loaded.Reservations()
	if len(reservations) != 1 {
		t.Fatalf("got %d reservations", len(reservations))
	}
	if reservations[0].Port != 9000 {
		t.Fatalf("got port %d", reservations[0].Port)
	}
}

func TestRunAllocatesAndPersists(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state")
	var out, errOut bytes.Buffer
	code := run([]string{"--range", "9100-9101", "--lease", "1m", "--state", state}, &out, &errOut)
	if code != 0 {
		t.Fatalf("first run code %d: %s", code, errOut.String())
	}
	if !strings.HasPrefix(out.String(), "9100 ") {
		t.Fatalf("unexpected output %q", out.String())
	}
	out.Reset()
	errOut.Reset()
	code = run([]string{"--range", "9100-9101", "--lease", "1m", "--state", state}, &out, &errOut)
	if code != 0 {
		t.Fatalf("second run code %d: %s", code, errOut.String())
	}
	if !strings.HasPrefix(out.String(), "9101 ") {
		t.Fatalf("unexpected output %q", out.String())
	}
}
