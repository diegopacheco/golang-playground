package migrate

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/diegopacheco/golang-playground/pocs/sqlc-fun/internal/sqlite"
	"github.com/diegopacheco/golang-playground/pocs/sqlc-fun/migrations"
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func file(body string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(body)}
}

func TestApplyRealMigrationsTwice(t *testing.T) {
	conn := openDB(t)
	ctx := context.Background()

	first, err := Apply(ctx, conn, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 3 {
		t.Fatalf("first run applied %d migrations, want 3", len(first))
	}
	second, err := Apply(ctx, conn, migrations.FS)
	if err != nil {
		t.Fatalf("second run must not re-create tables: %v", err)
	}
	if len(second) != 0 {
		t.Fatalf("second run applied %d, want 0 so restarting the app is safe", len(second))
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO authors (name) VALUES ('a')`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO books (author_id, title, price_cents, published_year) VALUES (1, 't', 1, 2000)`); err != nil {
		t.Fatalf("column from 0003 must exist after migrating: %v", err)
	}
}

func TestApplyRunsInVersionOrderNotNameOrder(t *testing.T) {
	conn := openDB(t)
	fsys := fstest.MapFS{
		"10_add_column.sql": file(`ALTER TABLE t ADD COLUMN b INTEGER;`),
		"9_create.sql":      file(`CREATE TABLE t (a INTEGER);`),
	}
	applied, err := Apply(context.Background(), conn, fsys)
	if err != nil {
		t.Fatalf("10 sorted before 9 as text would alter a missing table: %v", err)
	}
	if applied[0].Version != 9 || applied[1].Version != 10 {
		t.Fatalf("order = %d, %d", applied[0].Version, applied[1].Version)
	}
}

func TestFailedMigrationRollsBackAndIsNotRecorded(t *testing.T) {
	conn := openDB(t)
	ctx := context.Background()
	fsys := fstest.MapFS{
		"1_ok.sql":     file(`CREATE TABLE ok (a INTEGER);`),
		"2_broken.sql": file(`CREATE TABLE half (a INTEGER); INSERT INTO nowhere VALUES (1);`),
	}
	applied, err := Apply(ctx, conn, fsys)
	if err == nil {
		t.Fatal("want error from broken migration")
	}
	if len(applied) != 1 {
		t.Fatalf("applied %d, want only the good one", len(applied))
	}
	var tables int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = 'half'`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Fatal("half applied migration left table 'half' behind, so a retry would fail")
	}
	fsys["2_broken.sql"] = file(`CREATE TABLE half (a INTEGER);`)
	if _, err := Apply(ctx, conn, fsys); err != nil {
		t.Fatalf("fixed migration must apply on retry because the failed one was not recorded: %v", err)
	}
}

func TestLoadRejectsBadNames(t *testing.T) {
	tests := []struct {
		name string
		fsys fstest.MapFS
	}{
		{"missing number cannot be ordered", fstest.MapFS{"create.sql": file("")}},
		{"two files with one version would make the applied set ambiguous", fstest.MapFS{"1_a.sql": file(""), "001_b.sql": file("")}},
		{"version zero is reserved so the first real migration is never skipped", fstest.MapFS{"0_a.sql": file("")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Load(tt.fsys); err == nil {
				t.Fatal("want error")
			}
		})
	}
}
