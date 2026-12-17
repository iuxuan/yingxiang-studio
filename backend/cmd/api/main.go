package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/iuxuan/yingxiang-studio/backend/internal/devconfig"
	"github.com/iuxuan/yingxiang-studio/backend/internal/generation"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/iuxuan/yingxiang-studio/backend/internal/jobs"
	"github.com/iuxuan/yingxiang-studio/backend/internal/planning"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
	"github.com/iuxuan/yingxiang-studio/backend/internal/storage"
	"github.com/iuxuan/yingxiang-studio/backend/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	appEnv, err := devconfig.AppEnv()
	if err != nil {
		log.Fatal(err)
	}
	isProd := devconfig.IsProduction()
	dsn, err := devconfig.DatabaseURL()
	if err != nil {
		log.Fatal(err)
	}
	origins, err := devconfig.AllowedOrigins()
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatal("invalid database configuration")
	}
	config.MaxConns = 8
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		log.Fatal("cannot create database pool")
	}
	defer pool.Close()

	if devconfig.AutoMigrate() {
		migCtx, migCancel := context.WithTimeout(ctx, 30*time.Second)
		applied, migErr := migrations.Up(migCtx, pool)
		migCancel()
		if migErr != nil {
			log.Fatalf("automatic database migration failed: %v", migErr)
		}
		if applied > 0 {
			log.Printf("migrations: applied %d embedded migration(s)", applied)
		}
	}

	startup, cancel := context.WithTimeout(ctx, 8*time.Second)
	var schemaExists bool
	err = pool.QueryRow(startup, `
		SELECT to_regclass('dev_account') IS NOT NULL
		   AND to_regclass('dev_session') IS NOT NULL
		   AND to_regclass('comic_project') IS NOT NULL
		   AND to_regclass('generation_job') IS NOT NULL
		   AND EXISTS(
		     SELECT 1 FROM information_schema.columns
		     WHERE table_schema = current_schema()
		       AND table_name = 'generation_job'
		       AND column_name = 'cost_status'
		   )`).Scan(&schemaExists)
	cancel()
	if err != nil || !schemaExists {
		log.Fatal("database unavailable or migrations missing; set AUTO_MIGRATE=true or run go run ./cmd/migrate first")
	}

	dataDir := resolveDataDir(isProd)
	referenceRoot := filepath.Join(dataDir, "character-references")
	panelImageRoot := filepath.Join(dataDir, "panel-images")
	assetStore, err := storage.FromEnv(referenceRoot, panelImageRoot)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("storage: using %s asset backend", assetStore.Backend())

	gin.SetMode(gin.ReleaseMode)
	modeLabel := "local-development"
	if isProd {
		modeLabel = "production"
	}
	handler, err := identity.NewHandler(identity.PostgresStore{Pool: pool}, identity.Options{
		Origins:             origins,
		Cost:                devconfig.BcryptCost(),
		SecureCookie:        isProd || allHTTPSOrigins(origins),
		Mode:                modeLabel,
		DisableRegistration: !devconfig.RegistrationEnabled(),
	})
	if err != nil {
		log.Fatal("cannot initialize account service")
	}
	router := handler.Router()

	staticDir := resolveStaticDir()
	atlasPath := resolveAtlasPath(staticDir)

	projects := project.Store{
		Pool:           pool,
		ReferenceRoot:  referenceRoot,
		PanelImageRoot: panelImageRoot,
		Assets:         assetStore,
	}
	project.Register(router, handler, projects)
	planning.Register(router, handler, strings.TrimSpace(os.Getenv("ARK_STORYBOARD_MODEL")), strings.TrimSpace(os.Getenv("ARK_API_KEY")))

	maxLiveCalls := generation.MaxLiveCallsFromEnv()
	renderer := generation.NewRendererWithLimit(projects, strings.TrimSpace(os.Getenv("PANEL_GENERATION_MODE")), panelImageRoot, atlasPath, strings.TrimSpace(os.Getenv("ARK_API_KEY")), maxLiveCalls)
	renderer.SetAssetStore(assetStore)

	policy := jobs.PolicyFromEnv(renderer.AvailableMode())
	if renderer.AvailableMode() == "ark" {
		log.Printf("generation: Ark live mode enabled (model=%s, bootCap=%d, dailyLimit=%d, dailyBudgetFen=%d, ratePerMin=%d)",
			generation.ArkImageModelFromEnv(), maxLiveCalls, policy.DailyLimitPerUser, policy.DailyBudgetFen, policy.RateLimitPerMinute)
	}
	jobStore := jobs.Store{
		Pool:   pool,
		Policy: policy,
	}
	if recovered, err := jobStore.RecoverInterruptedRunning(ctx); err != nil {
		log.Printf("jobs: failed to recover interrupted running jobs: %v", err)
	} else if recovered > 0 {
		log.Printf("jobs: reconciled/marked %d interrupted running job(s) after restart", recovered)
	}

	redisAddr := resolveRedisAddr("REDIS_QUEUE_ADDR", isProd, "127.0.0.1:16379")
	var dispatcher jobs.Dispatcher
	if redisAddr != "" {
		if asynqRunner, err := jobs.StartAsynqRunner(ctx, redisAddr, jobs.DefaultQueue, jobStore, renderer); err == nil {
			dispatcher = asynqRunner
			log.Printf("jobs: Asynq worker connected to Redis queue at %s", redisAddr)
		} else {
			dispatcher = jobs.StartLocalRunner(jobStore, renderer)
			log.Printf("jobs: Redis queue at %s unavailable (%v); using bounded local fallback worker", redisAddr, err)
		}
	} else {
		dispatcher = jobs.StartLocalRunner(jobStore, renderer)
		log.Printf("jobs: Redis queue disabled/unconfigured; using bounded local worker with PostgreSQL persistence")
	}
	defer dispatcher.Shutdown()

	rateRedisAddr := resolveRedisAddr("REDIS_CACHE_ADDR", isProd, "127.0.0.1:16380")
	var rateLimiter jobs.RateLimiter
	if rateRedisAddr != "" {
		if rl, err := jobs.NewRedisRateLimiter(ctx, rateRedisAddr, "yingxiang:job:rl"); err == nil {
			rateLimiter = rl
			defer func() { _ = rl.Close() }()
			log.Printf("jobs: Redis burst rate limiter connected at %s", rateRedisAddr)
		} else {
			log.Printf("jobs: Redis cache at %s unavailable (%v); using PG transactional concurrency/quota admission", rateRedisAddr, err)
		}
	} else {
		log.Printf("jobs: Redis cache disabled/unconfigured; using PG transactional concurrency/quota admission")
	}

	generation.RegisterWithOptions(router, handler, projects, renderer, dispatcher.Backend())
	jobs.RegisterWithRateLimiter(router, handler, jobStore, renderer, dispatcher, rateLimiter)

	// Deployment readiness probe: verifies live PG pool, schema, queue backend, and asset storage (local or S3/R2).
	router.GET("/api/readyz", func(c *gin.Context) {
		probeCtx, probeCancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
		defer probeCancel()
		var ok bool
		pgErr := pool.QueryRow(probeCtx, `
			SELECT to_regclass('comic_project') IS NOT NULL
			   AND to_regclass('generation_job') IS NOT NULL`).Scan(&ok)
		storageErr := assetStore.CheckReady(probeCtx)
		if pgErr != nil || !ok || storageErr != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status":         "not_ready",
				"postgres":       statusWord(pgErr == nil && ok),
				"storage":        statusWord(storageErr == nil),
				"storageBackend": assetStore.Backend(),
				"queue":          dispatcher.Backend(),
			})
			return
		}
		payload := gin.H{
			"status":         "ready",
			"env":            appEnv,
			"postgres":       "ok",
			"storage":        "ok",
			"storageBackend": assetStore.Backend(),
			"queue":          dispatcher.Backend(),
			"mode":           renderer.AvailableMode(),
		}
		if renderer.AvailableMode() == "ark" {
			used, limit := renderer.LiveCallBudget()
			payload["arkBootUsed"] = used
			payload["arkBootLimit"] = limit
		}
		c.JSON(http.StatusOK, payload)
	})

	if registerSPAStatic(router, staticDir) {
		log.Printf("web: serving SPA frontend from %s", staticDir)
	}

	listenAddr := devconfig.ListenAddr()
	server := &http.Server{
		Addr:              listenAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      135 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    8192,
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		log.Fatalf("cannot listen on %s; verify that the port is available", server.Addr)
	}
	go func() {
		log.Printf("comic API (%s) listening on http://%s (allowed origins: %s)", appEnv, server.Addr, strings.Join(origins, ", "))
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

func resolveDataDir(isProd bool) string {
	if explicit := strings.TrimSpace(os.Getenv("DATA_DIR")); explicit != "" {
		return explicit
	}
	if isProd {
		return "./output"
	}
	return "../output"
}

func resolveStaticDir() string {
	explicit := strings.TrimSpace(os.Getenv("STATIC_DIR"))
	switch strings.ToLower(explicit) {
	case "off", "none", "false", "disabled":
		return ""
	}
	if explicit != "" {
		return explicit
	}
	for _, candidate := range []string{"./dist", "../dist"} {
		if info, err := os.Stat(filepath.Join(candidate, "index.html")); err == nil && info.Mode().IsRegular() {
			return candidate
		}
	}
	return ""
}

func resolveAtlasPath(staticDir string) string {
	if explicit := strings.TrimSpace(os.Getenv("ATLAS_PATH")); explicit != "" {
		return explicit
	}
	candidates := make([]string, 0, 3)
	if staticDir != "" {
		candidates = append(candidates, filepath.Join(staticDir, "assets", "comic", "demo-atlas.png"))
	}
	candidates = append(candidates,
		filepath.Join("public", "assets", "comic", "demo-atlas.png"),
		filepath.Join("..", "public", "assets", "comic", "demo-atlas.png"),
	)
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate
		}
	}
	return filepath.Join("..", "public", "assets", "comic", "demo-atlas.png")
}

func resolveRedisAddr(envName string, isProd bool, devDefault string) string {
	raw := strings.TrimSpace(os.Getenv(envName))
	switch strings.ToLower(raw) {
	case "off", "none", "false", "disabled":
		return ""
	case "":
		if isProd {
			return ""
		}
		return devDefault
	default:
		return raw
	}
}

func allHTTPSOrigins(origins []string) bool {
	if len(origins) == 0 {
		return false
	}
	for _, origin := range origins {
		if !strings.HasPrefix(strings.ToLower(origin), "https://") {
			return false
		}
	}
	return true
}

func statusWord(ok bool) string {
	if ok {
		return "ok"
	}
	return "error"
}
