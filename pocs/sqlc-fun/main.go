package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/diegopacheco/golang-playground/pocs/sqlc-fun/internal/library"
	"github.com/diegopacheco/golang-playground/pocs/sqlc-fun/internal/migrate"
	"github.com/diegopacheco/golang-playground/pocs/sqlc-fun/internal/sqlite"
	"github.com/diegopacheco/golang-playground/pocs/sqlc-fun/migrations"
)

var seed = map[string][]library.NewBook{
	"Ursula K. Le Guin": {
		{Title: "A Wizard of Earthsea", PriceCents: 1299, Year: 1968},
		{Title: "The Left Hand of Darkness", PriceCents: 1599, Year: 1969},
		{Title: "The Dispossessed", PriceCents: 1499, Year: 1974},
	},
	"Frank Herbert": {
		{Title: "Dune", PriceCents: 1899, Year: 1965},
	},
	"Iain M. Banks": {},
}

func main() {
	path := flag.String("db", ".run/library.db", "sqlite database file")
	flag.Parse()

	if err := run(context.Background(), *path); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, path string) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	conn, err := sqlite.Open(ctx, path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()

	if err := showMigrations(ctx, conn); err != nil {
		return err
	}
	repo := library.New(conn)
	if err := seedOnce(ctx, repo); err != nil {
		return err
	}
	if err := showErrors(ctx, repo); err != nil {
		return err
	}
	return showReports(ctx, repo)
}

func showMigrations(ctx context.Context, conn *sql.DB) error {
	applied, err := migrate.Apply(ctx, conn, migrations.FS)
	if err != nil {
		return err
	}
	fmt.Println("== Migrations")
	if len(applied) == 0 {
		fmt.Println("  schema is up to date")
	}
	for _, m := range applied {
		fmt.Printf("  applied %s\n", m.Name)
	}
	return nil
}

func seedOnce(ctx context.Context, repo *library.Repository) error {
	stats, err := repo.Stats(ctx)
	if err != nil {
		return err
	}
	fmt.Println("== Seed")
	if len(stats) > 0 {
		fmt.Printf("  %d authors already stored, skipping\n", len(stats))
		return nil
	}
	for _, name := range []string{"Ursula K. Le Guin", "Frank Herbert", "Iain M. Banks"} {
		author, err := repo.AddAuthorWithBooks(ctx, name, seed[name])
		if err != nil {
			return err
		}
		fmt.Printf("  author #%d %s with %d books\n", author.ID, author.Name, len(seed[name]))
	}
	return nil
}

func showErrors(ctx context.Context, repo *library.Repository) error {
	fmt.Println("== Typed errors")
	_, err := repo.AddAuthorWithBooks(ctx, "Frank Herbert", nil)
	fmt.Printf("  add Frank Herbert again      -> duplicate=%v\n", errors.Is(err, library.ErrDuplicateAuthor))

	_, err = repo.AddAuthorWithBooks(ctx, "Ted Chiang", []library.NewBook{
		{Title: "Exhalation", PriceCents: 1700, Year: 2019},
		{Title: "Free Book", PriceCents: -1},
	})
	fmt.Printf("  add Ted Chiang + bad price   -> invalid=%v\n", errors.Is(err, library.ErrInvalidBook))
	_, err = repo.Books(ctx, "Ted Chiang")
	fmt.Printf("  Ted Chiang after rollback    -> not found=%v\n", errors.Is(err, library.ErrAuthorNotFound))

	before, err := repo.CountBooks(ctx)
	if err != nil {
		return err
	}
	if _, err := repo.AddAuthorWithBooks(ctx, "Temp Author", []library.NewBook{{Title: "Draft", PriceCents: 100}}); err != nil {
		return err
	}
	if err := repo.RemoveAuthor(ctx, "Temp Author"); err != nil {
		return err
	}
	after, err := repo.CountBooks(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("  remove author cascades books -> books %d -> %d -> %d\n", before, before+1, after)
	return nil
}

func showReports(ctx context.Context, repo *library.Repository) error {
	stats, err := repo.Stats(ctx)
	if err != nil {
		return err
	}
	fmt.Println("== AuthorStats (LEFT JOIN + GROUP BY)")
	for _, s := range stats {
		fmt.Printf("  %-20s %d books  $%d.%02d\n", s.Name, s.Books, s.TotalCents/100, s.TotalCents%100)
	}
	books, err := repo.Books(ctx, "Ursula K. Le Guin")
	if err != nil {
		return err
	}
	fmt.Println("== ListBooksByAuthor(\"Ursula K. Le Guin\")")
	for _, b := range books {
		fmt.Printf("  #%d %-26s %d  $%d.%02d\n", b.ID, b.Title, b.PublishedYear.Int64, b.PriceCents/100, b.PriceCents%100)
	}
	return nil
}
