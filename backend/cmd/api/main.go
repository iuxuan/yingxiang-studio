package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/iuxuan/yingxiang-studio/backend/internal/devconfig"
	"github.com/iuxuan/yingxiang-studio/backend/internal/generation"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/iuxuan/yingxiang-studio/backend/internal/planning"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	dsn, err := devconfig.DatabaseURL()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatal("invalid local database configuration")
	}
	config.MaxConns = 5
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		log.Fatal("cannot create database pool")
	}
	defer pool.Close()
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	var schemaExists bool
	err = pool.QueryRow(startup, "SELECT to_regclass('dev_account') IS NOT NULL AND to_regclass('dev_session') IS NOT NULL AND to_regclass('comic_project') IS NOT NULL").Scan(&schemaExists)
	cancel()
	if err != nil || !schemaExists {
		log.Fatal("database unavailable or migrations missing; run go run ./cmd/migrate first")
	}
	gin.SetMode(gin.ReleaseMode)
	handler, err := identity.NewHandler(identity.PostgresStore{Pool: pool}, identity.Options{Origin: "http://127.0.0.1:4173"})
	if err != nil {
		log.Fatal("cannot initialize account service")
	}
	router := handler.Router()
	projects := project.Store{Pool: pool, ReferenceRoot: "../output/character-references"}
	project.Register(router, handler, projects)
	planning.Register(router, handler, strings.TrimSpace(os.Getenv("ARK_STORYBOARD_MODEL")), strings.TrimSpace(os.Getenv("ARK_API_KEY")))
	generation.Register(router, handler, projects, os.Getenv("PANEL_GENERATION_MODE"), "../output/panel-images", "../public/assets/comic/demo-atlas.png", strings.TrimSpace(os.Getenv("ARK_API_KEY")))
	server := &http.Server{Addr: "127.0.0.1:8081", Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 135 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8192}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		log.Fatal("cannot listen on 127.0.0.1:8081; verify that the port is available")
	}
	go func() {
		log.Println("local development comic API listening on http://127.0.0.1:8081")
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Print("comic API stopped unexpectedly")
			stop()
		}
	}()
	cleanup := time.NewTicker(time.Hour)
	defer cleanup.Stop()
	for {
		select {
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = server.Shutdown(shutdown)
			return
		case <-cleanup.C:
			timeout, cancel := context.WithTimeout(ctx, 5*time.Second)
			_, _ = pool.Exec(timeout, "DELETE FROM dev_session WHERE expires_at<now()")
			cancel()
		}
	}
}
