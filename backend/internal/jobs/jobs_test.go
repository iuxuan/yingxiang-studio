package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/devconfig"
	"github.com/iuxuan/yingxiang-studio/backend/internal/generation"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
	"github.com/iuxuan/yingxiang-studio/backend/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

const testOrigin = "http://127.0.0.1:4173"

func TestIdempotencyKeyAndRequestHash(t *testing.T) {
	if !validIdempotencyKey("job-key_01:abc.xyz") {
		t.Fatal("expected valid ASCII idempotency key")
	}
	for _, bad := range []string{"", "   ", "has space", "中文key", strings.Repeat("a", 129)} {
		if validIdempotencyKey(bad) {
			t.Fatalf("expected %q to be rejected", bad)
		}
	}

	pid := uuid.NewString()
	panelID := uuid.NewString()
	a := normalizeRequest(pid, generation.RenderRequest{Prompt: "  雨夜天台 ", PanelID: panelID, Sketch: 0, References: []project.ReferenceSelection{}})
	b := normalizeRequest(pid, generation.RenderRequest{Prompt: "雨夜天台", PanelID: panelID, Sketch: 0})
	if hashRequest(a) != hashRequest(b) {
		t.Fatal("normalized equivalent requests must produce identical hash")
	}
	c := normalizeRequest(pid, generation.RenderRequest{Prompt: "晴朗操场", PanelID: panelID, Sketch: 0})
	if hashRequest(a) == hashRequest(c) {
		t.Fatal("different prompts must produce distinct hash")
	}
}

func poolForTest(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn, err := devconfig.DatabaseURL()
	if err != nil {
		t.Skip("set POSTGRES_PASSWORD for real PG integration")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "jobs_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})
	for _, sql := range []string{migrations.IdentitySQL, migrations.ProjectSQL, migrations.JobsSQL} {
		if _, err = pool.Exec(ctx, strings.Split(sql, "-- +goose Down")[0]); err != nil {
			t.Fatal(err)
		}
	}
	return pool
}

func loadFixtureDraft(t *testing.T) project.Draft {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "project", "testdata", "draft.json"))
	if err != nil {
		t.Fatal(err)
	}
	var d project.Draft
	if err := json.Unmarshal(data, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

type actor struct {
	Cookie *http.Cookie
	CSRF   string
	User   identity.User
}

func callAPI(r http.Handler, a actor, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-XSRF-TOKEN", a.CSRF)
	req.Header.Set("X-Account-ID", a.User.ID)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if a.Cookie != nil {
		req.AddCookie(a.Cookie)
	}
	out := httptest.NewRecorder()
	r.ServeHTTP(out, req)
	return out
}

func requireStatus(t *testing.T, r *httptest.ResponseRecorder, want int) {
	t.Helper()
	if r.Code != want {
		t.Fatalf("status %d want %d: %s", r.Code, want, r.Body.String())
	}
}

func readSession(t *testing.T, r *httptest.ResponseRecorder, prev actor) actor {
	t.Helper()
	requireStatus(t, r, 200)
	var s struct {
		User identity.User `json:"user"`
		CSRF string        `json:"csrfToken"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	a := actor{User: s.User, CSRF: s.CSRF, Cookie: prev.Cookie}
	for _, c := range r.Result().Cookies() {
		if c.Name == identity.CookieName {
			a.Cookie = c
		}
	}
	return a
}

func registerUser(t *testing.T, r http.Handler, name string) actor {
	guest := readSession(t, callAPI(r, actor{}, "GET", "/api/auth/session", nil, nil), actor{})
	return readSession(t, callAPI(r, guest, "POST", "/api/auth/register", map[string]string{
		"username": name,
		"password": "long-test-password",
	}, nil), guest)
}

func saveFixtureProject(t *testing.T, r http.Handler, a actor) project.Draft {
	t.Helper()
	d := loadFixtureDraft(t)
	d.ID = uuid.NewString()
	res := callAPI(r, a, "POST", "/api/projects", d, map[string]string{"Idempotency-Key": d.ID})
	requireStatus(t, res, 200)
	var saved project.Draft
	if err := json.Unmarshal(res.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	return saved
}

func newTestRouter(t *testing.T, pool *pgxpool.Pool, imgRoot string, renderer PanelRenderer, dispatcher Dispatcher) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	auth, err := identity.NewHandler(identity.PostgresStore{Pool: pool}, identity.Options{Origin: testOrigin, Cost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	r := auth.Router()
	projects := project.Store{Pool: pool}
	project.Register(r, auth, projects)
	genRenderer, ok := renderer.(*generation.Renderer)
	if !ok {
		genRenderer = generation.NewRenderer(projects, "mock", imgRoot, filepath.Join("..", "..", "..", "public", "assets", "comic", "demo-atlas.png"), "")
	}
	backend := ""
	if dispatcher != nil {
		backend = dispatcher.Backend()
	}
	generation.RegisterWithOptions(r, auth, projects, genRenderer, backend)
	Register(r, auth, Store{Pool: pool}, renderer, dispatcher)
	return r
}

type countingRenderer struct {
	inner PanelRenderer
	calls atomic.Int32
	fail  error
}

func (c *countingRenderer) AvailableMode() string { return c.inner.AvailableMode() }

func (c *countingRenderer) ValidateAndResolve(ctx context.Context, owner string, input generation.RenderRequest) ([]string, []project.AnchorSnapshot, error) {
	return c.inner.ValidateAndResolve(ctx, owner, input)
}

func (c *countingRenderer) Render(ctx context.Context, owner string, input generation.RenderRequest) (*project.GeneratedImage, error) {
	c.calls.Add(1)
	if c.fail != nil {
		return nil, c.fail
	}
	return c.inner.Render(ctx, owner, input)
}

func waitForJobStatus(t *testing.T, r http.Handler, a actor, jobID string, want string) Job {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		res := callAPI(r, a, "GET", "/api/jobs/"+jobID, nil, nil)
		requireStatus(t, res, 200)
		var job Job
		if err := json.Unmarshal(res.Body.Bytes(), &job); err != nil {
			t.Fatal(err)
		}
		if job.Status == want {
			return job
		}
		if job.Status == StatusFailed || job.Status == StatusCancelled || job.Status == StatusSucceeded {
			t.Fatalf("job %s reached terminal status %s (err=%q), want %s", jobID, job.Status, job.ErrorMessage, want)
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for job %s to reach %s", jobID, want)
	return Job{}
}

func TestJobsLifecycleAndIdempotencyWithPostgreSQL(t *testing.T) {
	pool := poolForTest(t)
	imgRoot := t.TempDir()
	projects := project.Store{Pool: pool}
	baseRenderer := generation.NewRenderer(projects, "mock", imgRoot, filepath.Join("..", "..", "..", "public", "assets", "comic", "demo-atlas.png"), "")
	if baseRenderer.AvailableMode() != "mock" {
		t.Fatalf("expected mock renderer available, got %q", baseRenderer.AvailableMode())
	}
	counter := &countingRenderer{inner: baseRenderer}
	jobStore := Store{Pool: pool}
	runner := StartLocalRunner(jobStore, counter)
	t.Cleanup(runner.Shutdown)

	r := newTestRouter(t, pool, imgRoot, counter, runner)
	alice := registerUser(t, r, "alice_jobs")
	bob := registerUser(t, r, "bob_jobs")
	saved := saveFixtureProject(t, r, alice)
	panelID := saved.Panels[0].ID

	// Capability endpoint advertises async jobs and queue backend.
	capRes := callAPI(r, alice, "GET", "/api/panel-images", nil, nil)
	requireStatus(t, capRes, 200)
	var capBody map[string]any
	if err := json.Unmarshal(capRes.Body.Bytes(), &capBody); err != nil {
		t.Fatal(err)
	}
	if capBody["asyncJobs"] != true || capBody["queue"] != "local-fallback" {
		t.Fatalf("unexpected capability body: %#v", capBody)
	}

	reqBody := generation.RenderRequest{
		Prompt:       "清晨走廊，女主抱着书回头微笑",
		Sketch:       0,
		SamplePreset: "rainy-roof",
		PanelID:      panelID,
	}

	// Missing Idempotency-Key rejected with 400.
	requireStatus(t, callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", reqBody, nil), 400)

	// Foreign user gets 404 even when asking for saved references.
	foreignReq := reqBody
	foreignReq.UseSavedReferences = true
	requireStatus(t, callAPI(r, bob, "POST", "/api/projects/"+saved.ID+"/panel-jobs", foreignReq, map[string]string{
		"Idempotency-Key": "bob-attempt-1",
	}), 404)

	// Unsaved references fail with 409 before creating a job.
	unsavedReq := reqBody
	unsavedReq.References = []project.ReferenceSelection{{
		CharacterID: saved.Characters[0].ID,
		VersionID:   uuid.NewString(),
		View:        "FRONT",
	}}
	requireStatus(t, callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", unsavedReq, map[string]string{
		"Idempotency-Key": "alice-unsaved-1",
	}), 409)

	// Create async job -> 202 Accepted.
	key := "alice-job-" + uuid.NewString()
	createRes := callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", reqBody, map[string]string{
		"Idempotency-Key": key,
	})
	requireStatus(t, createRes, 202)
	var created Job
	if err := json.Unmarshal(createRes.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Status != StatusQueued || created.ProjectID != saved.ID || created.PanelID != panelID {
		t.Fatalf("unexpected created job: %#v", created)
	}

	// Identical idempotent replay -> 200 OK with same job ID.
	replayRes := callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", reqBody, map[string]string{
		"Idempotency-Key": key,
	})
	requireStatus(t, replayRes, 200)
	var replayed Job
	if err := json.Unmarshal(replayRes.Body.Bytes(), &replayed); err != nil {
		t.Fatal(err)
	}
	if replayed.ID != created.ID {
		t.Fatalf("replay created distinct job %s != %s", replayed.ID, created.ID)
	}

	// Mutated payload with same key -> 409 Conflict.
	mutated := reqBody
	mutated.Prompt = "黄昏天台，完全不同的分镜描述"
	requireStatus(t, callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", mutated, map[string]string{
		"Idempotency-Key": key,
	}), 409)

	// Wait for background execution to finish.
	done := waitForJobStatus(t, r, alice, created.ID, StatusSucceeded)
	if done.Result == nil || done.Result.ID == "" || done.Result.Source != "mock" {
		t.Fatalf("missing resultImage on succeeded job: %#v", done)
	}
	if done.Attempts != 1 || counter.calls.Load() != 1 {
		t.Fatalf("expected exactly 1 execution, got attempts=%d calls=%d", done.Attempts, counter.calls.Load())
	}

	// Verify JPEG file exists atomically on disk and is served to owner only.
	imgBytes, err := os.ReadFile(filepath.Join(imgRoot, alice.User.ID, done.Result.ID+".jpg"))
	if err != nil {
		t.Fatalf("expected persisted image on disk: %v", err)
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(imgBytes)); err != nil {
		t.Fatalf("persisted file is not valid JPEG: %v", err)
	}
	fetchRes := callAPI(r, alice, "GET", "/api/panel-images/"+alice.User.ID+"/"+done.Result.ID, nil, nil)
	requireStatus(t, fetchRes, 200)

	// Simulate page refresh / server restart with a brand-new router instance.
	restartedRouter := newTestRouter(t, pool, imgRoot, counter, nil)
	listRes := callAPI(restartedRouter, alice, "GET", "/api/projects/"+saved.ID+"/jobs?panelId="+panelID, nil, nil)
	requireStatus(t, listRes, 200)
	var listBody struct {
		Jobs []Job `json:"jobs"`
	}
	if err := json.Unmarshal(listRes.Body.Bytes(), &listBody); err != nil {
		t.Fatal(err)
	}
	if len(listBody.Jobs) != 1 || listBody.Jobs[0].ID != created.ID || listBody.Jobs[0].Result == nil || listBody.Jobs[0].Result.ID != done.Result.ID {
		t.Fatalf("expected recovered job after restart, got %#v", listBody.Jobs)
	}

	// Project panel was NOT silently overwritten before user explicitly adopts.
	projRes := callAPI(restartedRouter, alice, "GET", "/api/projects/"+saved.ID, nil, nil)
	requireStatus(t, projRes, 200)
	var afterProject project.Draft
	if err := json.Unmarshal(projRes.Body.Bytes(), &afterProject); err != nil {
		t.Fatal(err)
	}
	if afterProject.Panels[0].GeneratedImage != nil {
		t.Fatalf("expected panel generatedImage untouched prior to user adoption, got %#v", afterProject.Panels[0].GeneratedImage)
	}

	// Account isolation: Bob gets 404 on job lookup, project jobs list, and cancel.
	requireStatus(t, callAPI(restartedRouter, bob, "GET", "/api/jobs/"+created.ID, nil, nil), 404)
	requireStatus(t, callAPI(restartedRouter, bob, "GET", "/api/projects/"+saved.ID+"/jobs", nil, nil), 404)
	requireStatus(t, callAPI(restartedRouter, bob, "POST", "/api/jobs/"+created.ID+"/cancel", nil, nil), 404)
}

func TestJobFailureAndCancellationDoNotDamageProject(t *testing.T) {
	pool := poolForTest(t)
	imgRoot := t.TempDir()
	projects := project.Store{Pool: pool}
	baseRenderer := generation.NewRenderer(projects, "mock", imgRoot, filepath.Join("..", "..", "..", "public", "assets", "comic", "demo-atlas.png"), "")

	// 1) Failure case with failing renderer.
	failing := &countingRenderer{inner: baseRenderer, fail: errors.New("模拟上游模型超时，请重试")}
	jobStore := Store{Pool: pool}
	runner := StartLocalRunner(jobStore, failing)
	t.Cleanup(runner.Shutdown)

	r := newTestRouter(t, pool, imgRoot, failing, runner)
	alice := registerUser(t, r, "alice_fail_cancel")
	saved := saveFixtureProject(t, r, alice)
	panelID := saved.Panels[0].ID

	// Persist an adopted generated image on panel 0 first to prove failure never damages it.
	existingImg := &project.GeneratedImage{ID: uuid.NewString(), Source: "mock"}
	saved.Panels[0].GeneratedImage = existingImg
	putRes := callAPI(r, alice, "PUT", "/api/projects/"+saved.ID+"/draft", saved, nil)
	requireStatus(t, putRes, 200)

	reqBody := generation.RenderRequest{
		Prompt:  "触发失败路径的分镜",
		Sketch:  1,
		PanelID: panelID,
	}
	failCreate := callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", reqBody, map[string]string{
		"Idempotency-Key": "fail-job-1",
	})
	requireStatus(t, failCreate, 202)
	var failJob Job
	_ = json.Unmarshal(failCreate.Body.Bytes(), &failJob)

	failed := waitForJobStatus(t, r, alice, failJob.ID, StatusFailed)
	if !strings.Contains(failed.ErrorMessage, "模拟上游模型超时") {
		t.Fatalf("unexpected errorMessage: %q", failed.ErrorMessage)
	}

	// Cancelling a terminal FAILED job returns 409 along with current job state.
	cancelFailed := callAPI(r, alice, "POST", "/api/jobs/"+failJob.ID+"/cancel", nil, nil)
	requireStatus(t, cancelFailed, 409)
	var conflictBody struct {
		Error string `json:"error"`
		Job   Job    `json:"job"`
	}
	if err := json.Unmarshal(cancelFailed.Body.Bytes(), &conflictBody); err != nil {
		t.Fatal(err)
	}
	if conflictBody.Job.ID != failJob.ID || conflictBody.Job.Status != StatusFailed {
		t.Fatalf("expected 409 to echo persisted failed job, got %#v", conflictBody)
	}

	// Verify existing adopted panel image is completely intact.
	projRes := callAPI(r, alice, "GET", "/api/projects/"+saved.ID, nil, nil)
	requireStatus(t, projRes, 200)
	var reloaded project.Draft
	_ = json.Unmarshal(projRes.Body.Bytes(), &reloaded)
	if reloaded.Panels[0].GeneratedImage == nil || reloaded.Panels[0].GeneratedImage.ID != existingImg.ID {
		t.Fatalf("existing adopted image damaged after failed job: %#v", reloaded.Panels[0].GeneratedImage)
	}

	// 2) Queued cancellation with nil dispatcher (stays QUEUED until cancelled).
	pausedRouter := newTestRouter(t, pool, imgRoot, failing, nil)
	queuedCreate := callAPI(pausedRouter, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", reqBody, map[string]string{
		"Idempotency-Key": "cancel-queued-1",
	})
	requireStatus(t, queuedCreate, 202)
	var queuedJob Job
	_ = json.Unmarshal(queuedCreate.Body.Bytes(), &queuedJob)

	cancelRes := callAPI(pausedRouter, alice, "POST", "/api/jobs/"+queuedJob.ID+"/cancel", nil, nil)
	requireStatus(t, cancelRes, 200)
	var cancelled Job
	_ = json.Unmarshal(cancelRes.Body.Bytes(), &cancelled)
	if cancelled.Status != StatusCancelled || cancelled.FinishedAt == nil {
		t.Fatalf("expected CANCELLED job with finishedAt, got %#v", cancelled)
	}

	// Late worker attempting to execute cancelled job must skip without calling renderer.
	callsBefore := failing.calls.Load()
	exec := Executor{Store: jobStore, Renderer: failing}
	if err := exec.Execute(context.Background(), queuedJob.ID); err != nil {
		t.Fatalf("unexpected error executing cancelled job: %v", err)
	}
	if failing.calls.Load() != callsBefore {
		t.Fatal("renderer must not execute a cancelled job")
	}
}

func TestRestartRecoveryInterruptedRunningAndStaleQueued(t *testing.T) {
	pool := poolForTest(t)
	imgRoot := t.TempDir()
	projects := project.Store{Pool: pool}
	baseRenderer := generation.NewRenderer(projects, "mock", imgRoot, filepath.Join("..", "..", "..", "public", "assets", "comic", "demo-atlas.png"), "")
	jobStore := Store{Pool: pool}

	r := newTestRouter(t, pool, imgRoot, baseRenderer, nil)
	alice := registerUser(t, r, "alice_recovery")
	saved := saveFixtureProject(t, r, alice)
	panelID := saved.Panels[0].ID

	req := generation.RenderRequest{Prompt: "中断恢复测试", Sketch: 2, PanelID: panelID}
	runningJob, created, err := jobStore.CreateOrReplay(context.Background(), alice.User.ID, saved.ID, req, "recover-running-1")
	if err != nil || !created {
		t.Fatalf("create runningJob: %v", err)
	}
	claimed, ok, err := jobStore.Claim(context.Background(), runningJob.ID)
	if err != nil || !ok || claimed.Status != StatusRunning {
		t.Fatalf("claim failed: ok=%v err=%v", ok, err)
	}

	// Simulate process restart recovery.
	n, err := jobStore.RecoverInterruptedRunning(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("expected 1 interrupted job recovered, got n=%d err=%v", n, err)
	}
	got, err := jobStore.Get(context.Background(), alice.User.ID, runningJob.ID)
	if err != nil || got.Status != StatusFailed || got.FinishedAt == nil {
		t.Fatalf("expected interrupted job marked FAILED, got %#v err=%v", got, err)
	}

	// Simulate an orphaned QUEUED job that missed Redis dispatch.
	staleJob, created, err := jobStore.CreateOrReplay(context.Background(), alice.User.ID, saved.ID, req, "recover-stale-1")
	if err != nil || !created {
		t.Fatalf("create staleJob: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE generation_job SET updated_at = now() - interval '10 seconds' WHERE id = $1`, staleJob.ID); err != nil {
		t.Fatal(err)
	}
	staleIDs, err := jobStore.ListStaleQueued(context.Background(), 4*time.Second, 20)
	if err != nil || len(staleIDs) != 1 || staleIDs[0] != staleJob.ID {
		t.Fatalf("expected stale queued job %s, got %#v err=%v", staleJob.ID, staleIDs, err)
	}
}

func TestAsynqRedisEndToEnd(t *testing.T) {
	pool := poolForTest(t)
	redisAddr := strings.TrimSpace(os.Getenv("REDIS_QUEUE_ADDR"))
	if redisAddr == "" {
		redisAddr = "127.0.0.1:16379"
	}
	probe := redis.NewClient(&redis.Options{Addr: redisAddr})
	pingCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	pingErr := probe.Ping(pingCtx).Err()
	cancel()
	_ = probe.Close()
	if pingErr != nil {
		t.Skipf("Redis queue at %s unavailable (%v); start Redis queue to run Asynq integration test", redisAddr, pingErr)
	}

	imgRoot := t.TempDir()
	projects := project.Store{Pool: pool}
	renderer := generation.NewRenderer(projects, "mock", imgRoot, filepath.Join("..", "..", "..", "public", "assets", "comic", "demo-atlas.png"), "")
	if renderer.AvailableMode() != "mock" {
		t.Fatalf("expected mock mode, got %q", renderer.AvailableMode())
	}
	jobStore := Store{Pool: pool}
	queueName := "test_panel_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	runner, err := StartAsynqRunner(context.Background(), redisAddr, queueName, jobStore, renderer)
	if err != nil {
		t.Fatalf("StartAsynqRunner failed: %v", err)
	}
	t.Cleanup(runner.Shutdown)

	if runner.Backend() != "asynq-redis" {
		t.Fatalf("expected asynq-redis backend, got %q", runner.Backend())
	}

	r := newTestRouter(t, pool, imgRoot, renderer, runner)
	alice := registerUser(t, r, "alice_asynq")
	saved := saveFixtureProject(t, r, alice)
	panelID := saved.Panels[0].ID

	createRes := callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", generation.RenderRequest{
		Prompt:       "Asynq + Redis 真实队列单格渲染测试",
		Sketch:       3,
		SamplePreset: "rainy-roof",
		PanelID:      panelID,
	}, map[string]string{"Idempotency-Key": "asynq-e2e-" + uuid.NewString()})
	requireStatus(t, createRes, 202)
	var created Job
	if err := json.Unmarshal(createRes.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	done := waitForJobStatus(t, r, alice, created.ID, StatusSucceeded)
	if done.Result == nil || done.Result.ID == "" {
		t.Fatalf("expected resultImage from Asynq worker, got %#v", done)
	}
	imgBytes, err := os.ReadFile(filepath.Join(imgRoot, alice.User.ID, done.Result.ID+".jpg"))
	if err != nil {
		t.Fatalf("expected JPEG file on disk: %v", err)
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(imgBytes)); err != nil {
		t.Fatalf("invalid JPEG output: %v", err)
	}
	fetchRes := callAPI(r, alice, "GET", "/api/panel-images/"+alice.User.ID+"/"+done.Result.ID, nil, nil)
	requireStatus(t, fetchRes, 200)
}
