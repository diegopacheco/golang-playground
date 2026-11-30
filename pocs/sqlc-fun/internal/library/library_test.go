package library

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/diegopacheco/golang-playground/pocs/sqlc-fun/internal/migrate"
	"github.com/diegopacheco/golang-playground/pocs/sqlc-fun/internal/sqlite"
	"github.com/diegopacheco/golang-playground/pocs/sqlc-fun/migrations"
)

func newRepo(t *testing.T) *Repository {
	t.Helper()
	ctx := context.Background()
	conn, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := migrate.Apply(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	return New(conn)
}

func TestAddAuthorWithBooks(t *testing.T) {
	tests := []struct {
		name      string
		books     []NewBook
		wantErr   error
		wantBooks int64
	}{
		{"valid books are stored with the author", []NewBook{{Title: "A", PriceCents: 100, Year: 2001}, {Title: "B", PriceCents: 0}}, nil, 2},
		{"one negative price rolls back the author and the earlier books so no half written author exists", []NewBook{{Title: "A", PriceCents: 100}, {Title: "B", PriceCents: -5}}, ErrInvalidBook, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			repo := newRepo(t)
			_, err := repo.AddAuthorWithBooks(ctx, "Ana", tt.books)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			count, err := repo.CountBooks(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if count != tt.wantBooks {
				t.Fatalf("books = %d, want %d", count, tt.wantBooks)
			}
			_, err = repo.Books(ctx, "Ana")
			if authorStored := err == nil; authorStored != (tt.wantErr == nil) {
				t.Fatalf("author stored = %v, err = %v", authorStored, err)
			}
		})
	}
}

func TestDuplicateAuthorIsATypedError(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	if _, err := repo.AddAuthorWithBooks(ctx, "Ana", nil); err != nil {
		t.Fatal(err)
	}
	_, err := repo.AddAuthorWithBooks(ctx, "Ana", nil)
	if !errors.Is(err, ErrDuplicateAuthor) {
		t.Fatalf("err = %v, want ErrDuplicateAuthor so callers can answer 409 instead of 500", err)
	}
}

func TestBooksAreOrderedByYearThenTitle(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	_, err := repo.AddAuthorWithBooks(ctx, "Ana", []NewBook{
		{Title: "Late", PriceCents: 1, Year: 2020},
		{Title: "Zeta", PriceCents: 1, Year: 1990},
		{Title: "Alpha", PriceCents: 1, Year: 1990},
	})
	if err != nil {
		t.Fatal(err)
	}
	books, err := repo.Books(ctx, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, b := range books {
		got = append(got, b.Title)
	}
	want := []string{"Alpha", "Zeta", "Late"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
	if !books[0].PublishedYear.Valid || books[0].PublishedYear.Int64 != 1990 {
		t.Fatalf("published_year = %+v, want 1990 from migration 0003", books[0].PublishedYear)
	}
}

func TestStatsIncludeAuthorsWithoutBooks(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	if _, err := repo.AddAuthorWithBooks(ctx, "Bo", []NewBook{{Title: "X", PriceCents: 250}, {Title: "Y", PriceCents: 750}}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.AddAuthorWithBooks(ctx, "Al", nil); err != nil {
		t.Fatal(err)
	}
	stats, err := repo.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 2 {
		t.Fatalf("stats rows = %d, want 2 because LEFT JOIN must keep authors with no books", len(stats))
	}
	if stats[0].Name != "Al" || stats[0].Books != 0 || stats[0].TotalCents != 0 {
		t.Fatalf("Al = %+v, want 0 books and 0 cents, not NULL", stats[0])
	}
	if stats[1].Books != 2 || stats[1].TotalCents != 1000 {
		t.Fatalf("Bo = %+v, want 2 books and 1000 cents", stats[1])
	}
}

func TestRemoveAuthor(t *testing.T) {
	tests := []struct {
		name    string
		remove  string
		wantErr error
		left    int64
	}{
		{"removing an author cascades to its books so no orphan rows remain", "Ana", nil, 0},
		{"removing an unknown author is reported so a typo is not a silent success", "Nobody", ErrAuthorNotFound, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			repo := newRepo(t)
			if _, err := repo.AddAuthorWithBooks(ctx, "Ana", []NewBook{{Title: "A", PriceCents: 1}}); err != nil {
				t.Fatal(err)
			}
			if err := repo.RemoveAuthor(ctx, tt.remove); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			left, err := repo.CountBooks(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if left != tt.left {
				t.Fatalf("books left = %d, want %d", left, tt.left)
			}
		})
	}
}
