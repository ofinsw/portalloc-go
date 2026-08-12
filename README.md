# portalloc-go

Allocate a free local port from an inclusive range and persist the lease on disk. Expired leases are pruned when the state file is loaded.

go install github.com/ofinsw/portalloc-go@latest
portalloc --range 9000-9100 --lease 60s

Reservations live in the user cache directory by default. Set --state to choose another file.

portalloc --list
portalloc --release 9000
