package databasetest

import (
	"os"
	"strconv"
	"sync"
	"testing"
)

// Parallel is how many of a test binary's tests use the database at once, unless HARBINGER_TEST_DATABASE_PARALLEL
// says otherwise: the rest wait in Open. go test runs a binary a package, up to GOMAXPROCS of them side by side, and
// a test holds a few connections (its pool, and a server's), so the database sees a few times Parallel a package. At
// 4, a 32-thread machine running every package peaks near half of Postgres's default 100 connections; at 16 it runs
// out. Past 4 the suite is no faster: what's left is building it.
const Parallel = 4

// hold waits for one of the test binary's Parallel places and keeps it until tb ends. A test opening the database
// twice holds one place.
func hold(tb testing.TB) {
	tb.Helper()
	if _, held := holders.LoadOrStore(tb, true); held {
		return
	}
	placesOnce.Do(func() {
		n := Parallel
		if v, err := strconv.Atoi(os.Getenv("HARBINGER_TEST_DATABASE_PARALLEL")); err == nil && v > 0 {
			n = v
		}
		places = make(chan struct{}, n)
	})
	select {
	case places <- struct{}{}:
	case <-tb.Context().Done():
		tb.Fatal("waiting for the database: the test ended")
	}
	tb.Cleanup(func() {
		<-places
		holders.Delete(tb)
	})
}

var (
	placesOnce sync.Once
	places     chan struct{}
	holders    sync.Map // testing.TB -> true, while it holds a place
)
