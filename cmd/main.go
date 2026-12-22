package main

import (
	"context"
	"errors"
	"file-to-db/cmd/internal"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/jackc/pgx/v5"
)

const batchSize = 1000

func main() {
	fn := flag.String("f", "", "file to read from")
	dbUrl := flag.String("db", "", "database url")
	flag.Parse()

	if *fn == "" {
		fmt.Fprintln(os.Stderr, "error: file not specified")
		flag.Usage()
		os.Exit(1)
	}
	if *dbUrl == "" {
		fmt.Fprintln(os.Stderr, "error: database url not specified")
		flag.Usage()
		os.Exit(1)
	}
	if err := run(context.Background(), *fn, *dbUrl); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, fileName, dbURL string) error {
	stat, err := os.Stat(fileName)
	if err != nil {
		return err
	}
	if stat.IsDir() {
		return fmt.Errorf("%s is a directory", fileName)
	}
	if dbURL == "" {
		return errors.New("database url is required")
	}

	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	store := internal.NewStore(conn)
	if err := store.CreateTable(ctx); err != nil {
		return err
	}

	var read, inserted int64
	defer func() {
		log.Printf("%d rows read, %d inserted", read, inserted)
	}()
	for batch, err := range internal.StreamFile(fileName, batchSize) {
		if err != nil {
			return fmt.Errorf("read %s: %w", fileName, err)
		}
		n, err := store.Insert(ctx, batch)
		if err != nil {
			return err
		}
		read += int64(len(batch))
		inserted += n
	}
	return nil
}
