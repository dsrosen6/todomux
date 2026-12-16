// Command todomux-demo writes todomux's demo data into a new database, for
// `make demo`. It is a development tool and does not ship with todomux.
//
// Usage:
//
//	todomux-demo -db /tmp/todomux-demo/demo.db
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/dsrosen6/todomux/internal/demo"
	"github.com/dsrosen6/todomux/internal/local"
	"github.com/dsrosen6/todomux/internal/sqlite"
)

func main() {
	db := flag.String("db", "", "path of the new database to write (required)")
	flag.Parse()
	if *db == "" || flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(context.Background(), *db, time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, "todomux-demo:", err)
		os.Exit(1)
	}
}

// run seeds a new database at path. The service's clock starts a few days
// before now and moves on a little at every read, so tasks have Created
// and Updated times spread over the past days rather than all the same
// minute. It never passes now.
func run(ctx context.Context, path string, now time.Time) error {
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists: demo data goes only into a new database", path)
	}
	store, err := sqlite.Open(ctx, path)
	if err != nil {
		return err
	}
	defer store.Close()
	clock := now.Add(-5 * 24 * time.Hour)
	svc := local.New(store, local.WithClock(func() time.Time {
		if clock = clock.Add(23 * time.Minute); clock.After(now) {
			clock = now
		}
		return clock
	}))
	defer svc.Close()
	return demo.Seed(ctx, svc, now)
}
