// Command seed-catalog imports tracked affiliate programs into listed offers.
// The default is a dry-run. -write stores rows. The key is the program id, so
// a second write creates nothing new.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"affilio-api/internal/database"
	"affilio-api/internal/seedcatalog"
)

func main() {
	file := flag.String("file", "", "path to affiliate programs JSON")
	write := flag.Bool("write", false, "store listings (default is a dry-run)")
	flag.Parse()
	if *file == "" {
		fmt.Fprintln(os.Stderr, "seed-catalog: -file is required")
		os.Exit(2)
	}
	programs, err := seedcatalog.ParseFile(*file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
		os.Exit(1)
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgresql://affilio:password@127.0.0.1:5432/affilio"
	}
	ctx := context.Background()
	db, err := database.Connect(ctx, dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()
	report, err := seedcatalog.Apply(ctx, db, programs, *write)
	if err != nil {
		fmt.Fprintf(os.Stderr, "seed-catalog: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(report.Text(*write))
}
