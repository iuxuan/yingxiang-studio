package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/hibiken/asynq"
	"github.com/iuxuan/yingxiang-studio/backend/internal/generation"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
	"github.com/redis/go-redis/v9"
)

const (
	TaskPanelRender = "comic:panel:render"
	DefaultQueue    = "panel_render"
)

type PanelRenderer interface {
	AvailableMode() string
	ValidateAndResolve(ctx context.Context, owner string, input generation.RenderRequest) ([]string, []project.AnchorSnapshot, error)
	Render(ctx context.Context, owner string, input generation.RenderRequest) (*project.GeneratedImage, error)
}

type taskPayload struct {
	JobID string `json:"jobId"`
}

// Dispatcher schedules persisted QUEUED jobs for asynchronous execution.
type Dispatcher interface {
	Enqueue(ctx context.Context, jobID string) error
	Cancel(ctx context.Context, jobID string)
	Backend() string
	Shutdown()
}

// Executor claims and runs a single persisted generation job.
type Executor struct {
	Store    Store
	Renderer PanelRenderer
}

func (e Executor) Execute(ctx context.Context, jobID string) error {
	job, claimed, err := e.Store.Claim(ctx, jobID)
	if err != nil {
		return err
	}
	if !claimed {
		return nil
	}

	renderCtx, cancel := context.WithTimeout(ctx, 130*time.Second)
	defer cancel()
	image, renderErr := e.Renderer.Render(renderCtx, job.OwnerID, job.Input)

	persistCtx, persistCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer persistCancel()
	if renderErr != nil {
		_ = e.Store.Fail(persistCtx, job.ID, renderErr.Error())
		return nil
	}
	if err := e.Store.Complete(persistCtx, job.ID, image); err != nil {
		log.Printf("jobs: failed to persist completed job %s: %v", job.ID, err)
		return err
	}
	return nil
}

// AsynqRunner drives persisted panel generation jobs over Redis/Asynq with a stale-queued PG recovery loop.
type AsynqRunner struct {
	client    *asynq.Client
	inspector *asynq.Inspector
	server    *asynq.Server
	queue     string
	store     Store
	stopCh    chan struct{}
	stopOnce  sync.Once
	wg        sync.WaitGroup
}

func StartAsynqRunner(ctx context.Context, redisAddr, queueName string, store Store, renderer PanelRenderer) (*AsynqRunner, error) {
	if queueName == "" {
		queueName = DefaultQueue
	}
	pingClient := redis.NewClient(&redis.Options{Addr: redisAddr})
	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	err := pingClient.Ping(pingCtx).Err()
	cancel()
	_ = pingClient.Close()
	if err != nil {
		return nil, err
	}

	opt := asynq.RedisClientOpt{Addr: redisAddr}
	exec := Executor{Store: store, Renderer: renderer}
	mux := asynq.NewServeMux()
	mux.HandleFunc(TaskPanelRender, func(taskCtx context.Context, task *asynq.Task) error {
		var payload taskPayload
		if err := json.Unmarshal(task.Payload(), &payload); err != nil || !validUUID(payload.JobID) {
			return nil
		}
		return exec.Execute(taskCtx, payload.JobID)
	})

	server := asynq.NewServer(opt, asynq.Config{
		Concurrency: 2,
		Queues:      map[string]int{queueName: 1},
		LogLevel:    asynq.WarnLevel,
	})
	if err := server.Start(mux); err != nil {
		return nil, err
	}
	client := asynq.NewClient(opt)
	inspector := asynq.NewInspector(opt)
	runner := &AsynqRunner{
		client:    client,
		inspector: inspector,
		server:    server,
		queue:     queueName,
		store:     store,
		stopCh:    make(chan struct{}),
	}
	runner.recoverStaleQueued(2 * time.Second)
	runner.startRecoveryLoop()
	return runner, nil
}

func (r *AsynqRunner) Enqueue(ctx context.Context, jobID string) error {
	payload, err := json.Marshal(taskPayload{JobID: jobID})
	if err != nil {
		return err
	}
	_, err = r.client.EnqueueContext(
		ctx,
		asynq.NewTask(TaskPanelRender, payload),
		asynq.Queue(r.queue),
		asynq.TaskID(jobID),
		asynq.MaxRetry(0),
		asynq.Timeout(140*time.Second),
	)
	if errors.Is(err, asynq.ErrDuplicateTask) || errors.Is(err, asynq.ErrTaskIDConflict) {
		return nil
	}
	return err
}

func (r *AsynqRunner) Cancel(_ context.Context, jobID string) {
	if r.inspector == nil || !validUUID(jobID) {
		return
	}
	_ = r.inspector.DeleteTask(r.queue, jobID)
}

func (r *AsynqRunner) Backend() string { return "asynq-redis" }

func (r *AsynqRunner) recoverStaleQueued(olderThan time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ids, err := r.store.ListStaleQueued(ctx, olderThan, 20)
	if err != nil {
		return
	}
	for _, id := range ids {
		_ = r.Enqueue(ctx, id)
	}
}

func (r *AsynqRunner) startRecoveryLoop() {
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-r.stopCh:
				return
			case <-ticker.C:
				r.recoverStaleQueued(4 * time.Second)
			}
		}
	}()
}

func (r *AsynqRunner) Shutdown() {
	r.stopOnce.Do(func() {
		close(r.stopCh)
		r.wg.Wait()
		r.server.Shutdown()
		_ = r.client.Close()
		_ = r.inspector.Close()
	})
}

// LocalRunner is a bounded in-process fallback worker used only when Redis queue is unavailable locally.
type LocalRunner struct {
	ch       chan string
	store    Store
	exec     Executor
	stopCh   chan struct{}
	stopOnce sync.Once
	wg       sync.WaitGroup
}

func StartLocalRunner(store Store, renderer PanelRenderer) *LocalRunner {
	r := &LocalRunner{
		ch:     make(chan string, 64),
		store:  store,
		exec:   Executor{Store: store, Renderer: renderer},
		stopCh: make(chan struct{}),
	}
	r.wg.Add(2)
	go func() {
		defer r.wg.Done()
		for {
			select {
			case <-r.stopCh:
				return
			case id := <-r.ch:
				_ = r.exec.Execute(context.Background(), id)
			}
		}
	}()
	go func() {
		defer r.wg.Done()
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-r.stopCh:
				return
			case <-ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				ids, err := r.store.ListStaleQueued(ctx, 2*time.Second, 20)
				cancel()
				if err == nil {
					for _, id := range ids {
						select {
						case r.ch <- id:
						default:
						}
					}
				}
			}
		}
	}()
	return r
}

func (r *LocalRunner) Enqueue(_ context.Context, jobID string) error {
	select {
	case <-r.stopCh:
		return errors.New("job runner shutting down")
	case r.ch <- jobID:
		return nil
	default:
		return errors.New("local job queue full; persisted in PostgreSQL for recovery")
	}
}

func (r *LocalRunner) Cancel(_ context.Context, _ string) {}

func (r *LocalRunner) Backend() string { return "local-fallback" }

func (r *LocalRunner) Shutdown() {
	r.stopOnce.Do(func() {
		close(r.stopCh)
		r.wg.Wait()
	})
}
