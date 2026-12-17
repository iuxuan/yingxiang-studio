package migrations

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/devconfig"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLoadEmbeddedMigrations(t *testing.T) {
	items, err := loadEmbeddedMigrations()
	if err != nil {
		t.Fatalf("loadEmbeddedMigrations failed: %v", err)
	}
	if len(items) < 4 {
		t.Fatalf("got %d migrations, want at least 4", len(items))
	}
	for i, item := range items {
		if item.version != int64(i+1) {
			t.Fatalf("migration[%d] version = %d, want %d", i, item.version, i+1)
		}
		if strings.Contains(item.upSQL, "-- +goose Down") {
			t.Fatalf("migration %s leaked Down statements into Up SQL", item.name)
		}
	}
}

func TestUpIdempotentOnRealPostgres(t *testing.T) {
	dsn, err := devconfig.DatabaseURL()
	if err != nil {
		t.Skip("set DATABASE_URL or POSTGRES_PASSWORD for real PostgreSQL migration test")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("cannot connect to PostgreSQL: %v", err)
	}
	schema := "migrate_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Skipf("local PostgreSQL unavailable: %v", err)
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		admin.Close()
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})

	firstApplied, err := Up(ctx, pool)
	if err != nil {
		t.Fatalf("first Up() failed: %v", err)
	}
	if firstApplied != 4 {
		t.Fatalf("first Up() applied %d migrations, want 4", firstApplied)
	}

	secondApplied, err := Up(ctx, pool)
	if err != nil {
		t.Fatalf("second Up() failed: %v", err)
	}
	if secondApplied != 0 {
		t.Fatalf("second Up() applied %d migrations, want 0 (idempotent)", secondApplied)
	}
}
