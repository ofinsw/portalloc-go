package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("portalloc", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rangeSpec := fs.String("range", "9000-9100", "inclusive local port range")
	lease := fs.Duration("lease", 60*time.Second, "reservation duration")
	statePath := fs.String("state", defaultStatePath(), "reservation state file")
	release := fs.Int("release", 0, "release a reserved port")
	list := fs.Bool("list", false, "list active reservations")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *lease <= 0 {
		fmt.Fprintln(stderr, "lease must be positive")
		return 2
	}
	start, end, err := ParseRange(*rangeSpec)
	if err != nil {
		fmt.Fprintf(stderr, "range: %v\n", err)
		return 2
	}
	alloc, err := LoadAllocator(*statePath, start, end, nil)
	if err != nil {
		fmt.Fprintf(stderr, "state: %v\n", err)
		return 1
	}
	if *release != 0 {
		if err := alloc.Release(*release); err != nil {
			fmt.Fprintf(stderr, "release: %v\n", err)
			return 1
		}
		if err := alloc.Save(*statePath); err != nil {
			fmt.Fprintf(stderr, "save: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "released %d\n", *release)
		return 0
	}
	if *list {
		for _, item := range alloc.Reservations() {
			fmt.Fprintf(stdout, "%d %s\n", item.Port, item.Expires.Format(time.RFC3339))
		}
		return 0
	}
	item, err := alloc.Allocate(*lease)
	if err != nil {
		fmt.Fprintf(stderr, "allocate: %v\n", err)
		return 1
	}
	if err := alloc.Save(*statePath); err != nil {
		fmt.Fprintf(stderr, "save: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "%d %s\n", item.Port, item.Expires.Format(time.RFC3339))
	return 0
}

func defaultStatePath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "portalloc.state"
	}
	return filepath.Join(dir, "portalloc", "leases.state")
}
