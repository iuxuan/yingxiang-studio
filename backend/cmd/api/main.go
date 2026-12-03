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
	"github.com/iuxuan/yingxiang-studio/backend/internal/jobs"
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
	config.MaxConns = 8
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		log.Fatal("cannot create database pool")
	}
	defer pool.Close()
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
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
		log.Fatal("database unavailable or migrations missing; run go run ./cmd/migrate first")
	}
	gin.SetMode(gin.ReleaseMode)
	handler, err := identity.NewHandler(identity.PostgresStore{Pool: pool}, identity.Options{Origin: "http://127.0.0.1:4173"})
	if err != nil {
		log.Fatal("cannot initialize account service")
	}
	router := handler.Router()
	referenceRoot := "../output/character-references"
	panelImageRoot := "../output/panel-images"
	projects := project.Store{Pool: pool, ReferenceRoot: referenceRoot, PanelImageRoot: panelImageRoot}
	project.Register(router, handler, projects)
	planning.Register(router, handler, strings.TrimSpace(os.Getenv("ARK_STORYBOARD_MODEL")), strings.TrimSpace(os.Getenv("ARK_API_KEY")))

	maxLiveCalls := generation.MaxLiveCallsFromEnv()
	renderer := generation.NewRendererWithLimit(projects, os.Getenv("PANEL_GENERATION_MODE"), panelImageRoot, "../public/assets/comic/demo-atlas.png", strings.TrimSpace(os.Getenv("ARK_API_KEY")), maxLiveCalls)
	policy := jobs.PolicyFromEnv(renderer.AvailableMode())
	if renderer.AvailableMode() == "ark" {
		log.Printf("generation: Ark live mode enabled (bootCap=%d, dailyLimit=%d, dailyBudgetFen=%d, ratePerMin=%d)",
			maxLiveCalls, policy.DailyLimitPerUser, policy.DailyBudgetFen, policy.RateLimitPerMinute)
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

	redisAddr := strings.TrimSpace(os.Getenv("REDIS_QUEUE_ADDR"))
	if redisAddr == "" {
		redisAddr = "127.0.0.1:16379"
	}
	var dispatcher jobs.Dispatcher
	if asynqRunner, err := jobs.StartAsynqRunner(ctx, redisAddr, jobs.DefaultQueue, jobStore, renderer); err == nil {
		dispatcher = asynqRunner
		log.Printf("jobs: Asynq worker connected to Redis queue at %s", redisAddr)
	} else {
		dispatcher = jobs.StartLocalRunner(jobStore, renderer)
		log.Printf("jobs: Redis queue at %s unavailable (%v); using bounded local fallback worker", redisAddr, err)
	}
	defer dispatcher.Shutdown()

	rateRedisAddr := strings.TrimSpace(os.Getenv("REDIS_CACHE_ADDR"))
	if rateRedisAddr == "" {
		rateRedisAddr = "127.0.0.1:16380"
	}
	var rateLimiter jobs.RateLimiter
	if rl, err := jobs.NewRedisRateLimiter(ctx, rateRedisAddr, "yingxiang:job:rl"); err == nil {
		rateLimiter = rl
		defer func() { _ = rl.Close() }()
		log.Printf("jobs: Redis burst rate limiter connected at %s", rateRedisAddr)
	} else {
		log.Printf("jobs: Redis cache at %s unavailable (%v); using PG transactional concurrency/quota admission", rateRedisAddr, err)
	}

	generation.RegisterWithOptions(router, handler, projects, renderer, dispatcher.Backend())
	jobs.RegisterWithRateLimiter(router, handler, jobStore, renderer, dispatcher, rateLimiter)

	// Deployment readiness probe: verifies live PG pool, schema, queue backend, and writable asset roots.
	router.GET("/api/readyz", func(c *gin.Context) {
		probeCtx, probeCancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer probeCancel()
		var ok bool
		pgErr := pool.QueryRow(probeCtx, `
			SELECT to_regclass('comic_project') IS NOT NULL
			   AND to_regclass('generation_job') IS NOT NULL`).Scan(&ok)
		storageErr := ensureWritableDir(referenceRoot)
		if storageErr == nil {
			storageErr = ensureWritableDir(panelImageRoot)
		}
		if pgErr != nil || !ok || storageErr != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status":   "not_ready",
				"postgres": statusWord(pgErr == nil && ok),
				"storage":  statusWord(storageErr == nil),
				"queue":    dispatcher.Backend(),
			})
			return
		}
		payload := gin.H{
			"status":   "ready",
			"postgres": "ok",
			"storage":  "ok",
			"queue":    dispatcher.Backend(),
			"mode":     renderer.AvailableMode(),
		}
		if renderer.AvailableMode() == "ark" {
			used, limit := renderer.LiveCallBudget()
			payload["arkBootUsed"] = used
			payload["arkBootLimit"] = limit
		}
		c.JSON(http.StatusOK, payload)
	})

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

func ensureWritableDir(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	probe, err := os.CreateTemp(dir, ".readyz-*")
	if err != nil {
		return err
	}
	name := probe.Name()
	_ = probe.Close()
	return os.Remove(name)
}

func statusWord(ok bool) string {
	if ok {
		return "ok"
	}
	return "error"
}
