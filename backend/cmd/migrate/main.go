package main

import (
	"context"
	"log"
	"time"

	"github.com/iuxuan/yingxiang-studio/backend/internal/devconfig"
	"github.com/iuxuan/yingxiang-studio/backend/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	dsn, err := devconfig.DatabaseURL()
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatal("invalid database configuration")
	}
	cfg.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		log.Fatal("cannot connect to database for migrations")
	}
	defer pool.Close()

	applied, err := migrations.Up(ctx, pool)
	if err != nil {
		log.Fatalf("migration failed: %v", err)
	}
	log.Printf("migrations up to date (applied %d new migration(s))", applied)
}
