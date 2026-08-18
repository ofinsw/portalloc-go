package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	ErrNoFreePort = errors.New("no free port in range")
	ErrOutOfRange = errors.New("port outside configured range")
	ErrNoLease    = errors.New("port is not leased")
)

type Lease struct {
	Port    int
	Expires time.Time
}

type Allocator struct {
	Start  int
	End    int
	leases map[int]time.Time
	now    func() time.Time
}

func NewAllocator(start, end int) *Allocator {
	return &Allocator{
		Start:  start,
		End:    end,
		leases: make(map[int]time.Time),
		now:    time.Now,
	}
}

func ParseRange(spec string) (int, int, error) {
	parts := strings.Split(spec, "-")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("expected START-END, got %q", spec)
	}
	start, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, 0, fmt.Errorf("start port: %w", err)
	}
	end, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return 0, 0, fmt.Errorf("end port: %w", err)
	}
	if start < 1 || end > 65535 || start > end {
		return 0, 0, fmt.Errorf("invalid port range %d-%d", start, end)
	}
	return start, end, nil
}

func (a *Allocator) prune(now time.Time) {
	for port, expires := range a.leases {
		if !expires.After(now) {
			delete(a.leases, port)
		}
	}
}

func (a *Allocator) Allocate(lease time.Duration) (Lease, error) {
	if lease <= 0 {
		return Lease{}, fmt.Errorf("lease duration must be positive")
	}
	now := a.now()
	a.prune(now)
	for port := a.Start; port <= a.End; port++ {
		if _, held := a.leases[port]; held {
			continue
		}
		expires := now.Add(lease)
		a.leases[port] = expires
		return Lease{Port: port, Expires: expires}, nil
	}
	return Lease{}, ErrNoFreePort
}

func (a *Allocator) Release(port int) error {
	if port < a.Start || port > a.End {
		return ErrOutOfRange
	}
	if _, held := a.leases[port]; !held {
		return ErrNoLease
	}
	delete(a.leases, port)
	return nil
}

func (a *Allocator) Reservations() []Lease {
	a.prune(a.now())
	out := make([]Lease, 0, len(a.leases))
	for port, expires := range a.leases {
		out = append(out, Lease{Port: port, Expires: expires})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Port < out[j].Port
	})
	return out
}

func (a *Allocator) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	for _, lease := range a.Reservations() {
		if _, err := fmt.Fprintf(w, "%d %d\n", lease.Port, lease.Expires.Unix()); err != nil {
			f.Close()
			os.Remove(tmp)
			return err
		}
	}
	if err := w.Flush(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func LoadAllocator(path string, start, end int, now func() time.Time) (*Allocator, error) {
	a := NewAllocator(start, end)
	if now != nil {
		a.now = now
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("line %d: expected PORT EXPIRY", lineNo)
		}
		port, err := strconv.Atoi(fields[0])
		if err != nil {
			return nil, fmt.Errorf("line %d: port: %w", lineNo, err)
		}
		if port < start || port > end {
			return nil, fmt.Errorf("line %d: port %d outside range", lineNo, port)
		}
		expires, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("line %d: expiry: %w", lineNo, err)
		}
		a.leases[port] = time.Unix(expires, 0)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	a.prune(a.now())
	return a, nil
}
