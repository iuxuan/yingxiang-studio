// envcheck verifies local development dependencies. It does not start a business API.
package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func main() {
	if err := check(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func check() error {
	password := os.Getenv("POSTGRES_PASSWORD")
	if password == "" {
		return fmt.Errorf("POSTGRES_PASSWORD is missing; load the root .env.local first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	gin.SetMode(gin.ReleaseMode)
	_ = gin.New()
	fmt.Println("PASS Gin dependency initialized (no HTTP server started)")
	dsn := &url.URL{Scheme: "postgres", User: url.UserPassword("yingxiang", password), Host: "127.0.0.1:15432", Path: "/yingxiang", RawQuery: "sslmode=disable"}
	config, err := pgxpool.ParseConfig(dsn.String())
	if err != nil {
		return fmt.Errorf("invalid local PostgreSQL configuration")
	}
	config.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return fmt.Errorf("cannot initialize local PostgreSQL pool")
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("PostgreSQL check failed; verify the local containers and password")
	}
	fmt.Println("PASS pgxpool connected to local PostgreSQL")
	for _, address := range []string{"127.0.0.1:16379", "127.0.0.1:16380"} {
		client := redis.NewClient(&redis.Options{Addr: address})
		err := client.Ping(ctx).Err()
		_ = client.Close()
		if err != nil {
			return fmt.Errorf("Redis check failed at %s", address)
		}
	}
	fmt.Println("PASS queue Redis and cache Redis PING")
	queue := fmt.Sprintf("envcheck-%d", time.Now().UnixNano())
	connection := asynq.RedisClientOpt{Addr: "127.0.0.1:16379"}
	server := asynq.NewServer(connection, asynq.Config{Concurrency: 1, Queues: map[string]int{queue: 1}, LogLevel: asynq.WarnLevel})
	done := make(chan struct{}, 1)
	mux := asynq.NewServeMux()
	mux.HandleFunc("env:ping", func(context.Context, *asynq.Task) error {
		done <- struct{}{}
		return nil
	})
	if err := server.Start(mux); err != nil {
		return fmt.Errorf("cannot start local Asynq check worker")
	}
	defer server.Shutdown()
	client := asynq.NewClient(connection)
	defer client.Close()
	if _, err := client.EnqueueContext(ctx, asynq.NewTask("env:ping", []byte("{}")), asynq.Queue(queue), asynq.MaxRetry(0), asynq.Timeout(5*time.Second)); err != nil {
		return fmt.Errorf("cannot enqueue local Asynq check task")
	}
	select {
	case <-done:
		fmt.Println("PASS Asynq enqueue and worker execution")
	case <-ctx.Done():
		return fmt.Errorf("local Asynq task timed out")
	}
	return nil
}
