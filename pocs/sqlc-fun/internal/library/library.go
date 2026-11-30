package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/diegopacheco/golang-playground/pocs/sqlc-fun/internal/db"
	"github.com/diegopacheco/golang-playground/pocs/sqlc-fun/internal/sqlite"
)

var (
	ErrAuthorNotFound  = errors.New("author not found")
	ErrDuplicateAuthor = errors.New("author already exists")
	ErrInvalidBook     = errors.New("invalid book")
)

type NewBook struct {
	Title      string
	PriceCents int64
	Year       int64
}

type Repository struct {
	conn    *sql.DB
	queries *db.Queries
}

func New(conn *sql.DB) *Repository {
	return &Repository{conn: conn, queries: db.New(conn)}
}

func (r *Repository) AddAuthorWithBooks(ctx context.Context, name string, books []NewBook) (author db.Author, err error) {
	tx, err := r.conn.BeginTx(ctx, nil)
	if err != nil {
		return db.Author{}, fmt.Errorf("begin: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback())
		}
	}()
	q := r.queries.WithTx(tx)

	author, err = q.CreateAuthor(ctx, name)
	if sqlite.IsUniqueViolation(err) {
		return db.Author{}, fmt.Errorf("%q: %w", name, ErrDuplicateAuthor)
	}
	if err != nil {
		return db.Author{}, fmt.Errorf("create author %q: %w", name, err)
	}
	for _, book := range books {
		_, err = q.CreateBook(ctx, db.CreateBookParams{
			AuthorID:      author.ID,
			Title:         book.Title,
			PriceCents:    book.PriceCents,
			PublishedYear: sql.NullInt64{Int64: book.Year, Valid: book.Year != 0},
		})
		if sqlite.IsCheckViolation(err) {
			return db.Author{}, fmt.Errorf("%q costs %d cents: %w", book.Title, book.PriceCents, ErrInvalidBook)
		}
		if err != nil {
			return db.Author{}, fmt.Errorf("create book %q: %w", book.Title, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return db.Author{}, fmt.Errorf("commit: %w", err)
	}
	return author, nil
}

func (r *Repository) Books(ctx context.Context, author string) ([]db.Book, error) {
	if _, err := r.queries.GetAuthorByName(ctx, author); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%q: %w", author, ErrAuthorNotFound)
		}
		return nil, fmt.Errorf("get author %q: %w", author, err)
	}
	books, err := r.queries.ListBooksByAuthor(ctx, author)
	if err != nil {
		return nil, fmt.Errorf("list books of %q: %w", author, err)
	}
	return books, nil
}

func (r *Repository) Stats(ctx context.Context) ([]db.AuthorStatsRow, error) {
	stats, err := r.queries.AuthorStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("author stats: %w", err)
	}
	return stats, nil
}

func (r *Repository) CountBooks(ctx context.Context) (int64, error) {
	count, err := r.queries.CountBooks(ctx)
	if err != nil {
		return 0, fmt.Errorf("count books: %w", err)
	}
	return count, nil
}

func (r *Repository) RemoveAuthor(ctx context.Context, name string) error {
	removed, err := r.queries.DeleteAuthor(ctx, name)
	if err != nil {
		return fmt.Errorf("delete author %q: %w", name, err)
	}
	if removed == 0 {
		return fmt.Errorf("%q: %w", name, ErrAuthorNotFound)
	}
	return nil
}
