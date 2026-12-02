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
	"sync"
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
	for _, sql := range []string{migrations.IdentitySQL, migrations.ProjectSQL, migrations.JobsSQL, migrations.JobQuotaSQL} {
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

func newTestRouter(t *testing.T, pool *pgxpool.Pool, imgRoot string, store Store, renderer PanelRenderer, dispatcher Dispatcher, limiter RateLimiter) *gin.Engine {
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
	RegisterWithRateLimiter(r, auth, store, renderer, dispatcher, limiter)
	return r
}

type countingRenderer struct {
	inner PanelRenderer
	mode  string
	calls atomic.Int32
	fail  error
}

func (c *countingRenderer) AvailableMode() string {
	if c.mode != "" {
		return c.mode
	}
	return c.inner.AvailableMode()
}

func (c *countingRenderer) ValidateAndResolve(ctx context.Context, owner string, input generation.RenderRequest) ([]string, []project.AnchorSnapshot, error) {
	return c.inner.ValidateAndResolve(ctx, owner, input)
}

func (c *countingRenderer) Render(ctx context.Context, owner string, input generation.RenderRequest) (*project.GeneratedImage, error) {
	return c.RenderWithHooks(ctx, owner, input, generation.RenderHooks{})
}

func (c *countingRenderer) RenderWithHooks(ctx context.Context, owner string, input generation.RenderRequest, hooks generation.RenderHooks) (*project.GeneratedImage, error) {
	c.calls.Add(1)
	if c.fail != nil {
		if hooks.OnStage != nil {
			if err := hooks.OnStage(StagePreparingInputs, 20); err != nil {
				return nil, err
			}
			if err := hooks.OnStage(StageRenderingModel, 55); err != nil {
				return nil, err
			}
		}
		return nil, c.fail
	}
	if hooked, ok := c.inner.(HookedPanelRenderer); ok {
		return hooked.RenderWithHooks(ctx, owner, input, hooks)
	}
	return c.inner.Render(ctx, owner, input)
}

type gatedRenderer struct {
	inner         PanelRenderer
	mode          string
	pauseAtStage  string
	entered       chan struct{}
	release       chan struct{}
	modelInvoked  atomic.Int32
	enteredOnce   sync.Once
}

func (g *gatedRenderer) AvailableMode() string {
	if g.mode != "" {
		return g.mode
	}
	return g.inner.AvailableMode()
}

func (g *gatedRenderer) ValidateAndResolve(ctx context.Context, owner string, input generation.RenderRequest) ([]string, []project.AnchorSnapshot, error) {
	return g.inner.ValidateAndResolve(ctx, owner, input)
}

func (g *gatedRenderer) Render(ctx context.Context, owner string, input generation.RenderRequest) (*project.GeneratedImage, error) {
	return g.RenderWithHooks(ctx, owner, input, generation.RenderHooks{})
}

func (g *gatedRenderer) RenderWithHooks(ctx context.Context, owner string, input generation.RenderRequest, hooks generation.RenderHooks) (*project.GeneratedImage, error) {
	if hooks.OnStage != nil {
		if err := hooks.OnStage(StagePreparingInputs, 20); err != nil {
			return nil, err
		}
		if g.pauseAtStage == StagePreparingInputs {
			g.enteredOnce.Do(func() { close(g.entered) })
			<-g.release
		}
		if err := hooks.OnStage(StageRenderingModel, 55); err != nil {
			return nil, err
		}
	}
	g.modelInvoked.Add(1)
	if g.pauseAtStage == StageRenderingModel {
		g.enteredOnce.Do(func() { close(g.entered) })
		<-g.release
	}
	if hooks.OnStage != nil {
		if err := hooks.OnStage(StagePersistingAsset, 85); err != nil {
			return nil, err
		}
	}
	return g.inner.Render(ctx, owner, input)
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
		if job.Status == StatusFailed || job.Status == StatusCancelled || job.Status == StatusSucceeded || job.Status == StatusNeedsReconciliation {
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

	r := newTestRouter(t, pool, imgRoot, jobStore, counter, runner, nil)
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
	if created.Status != StatusQueued || created.Stage != StageQueued || created.CancelCapability != CancelCapabilityNow {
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
	if done.Result == nil || done.Result.ID == "" || done.Progress != 100 || done.Stage != StageCompleted || done.CostStatus != CostZeroMock {
		t.Fatalf("unexpected succeeded job: %#v", done)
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
	requireStatus(t, callAPI(r, alice, "GET", "/api/panel-images/"+alice.User.ID+"/"+done.Result.ID, nil, nil), 200)

	// Verify quota ledger reflects 1 succeeded mock job.
	quotaRes := callAPI(r, alice, "GET", "/api/jobs/quota", nil, nil)
	requireStatus(t, quotaRes, 200)
	var q QuotaSummary
	if err := json.Unmarshal(quotaRes.Body.Bytes(), &q); err != nil {
		t.Fatal(err)
	}
	if q.DailyUsed != 1 || q.DailySucceeded != 1 || q.ActiveJobs != 0 || q.EstimatedSpendFen != 0 {
		t.Fatalf("unexpected quota summary: %#v", q)
	}

	// Simulate page refresh / server restart with a brand-new router instance.
	restartedRouter := newTestRouter(t, pool, imgRoot, jobStore, counter, nil, nil)
	listRes := callAPI(restartedRouter, alice, "GET", "/api/projects/"+saved.ID+"/jobs?panelId="+panelID, nil, nil)
	requireStatus(t, listRes, 200)
	var listBody struct {
		Jobs []Job `json:"jobs"`
	}
	if err := json.Unmarshal(listRes.Body.Bytes(), &listBody); err != nil {
		t.Fatal(err)
	}
	if len(listBody.Jobs) != 1 || listBody.Jobs[0].ID != created.ID {
		t.Fatalf("expected recovered job after restart, got %#v", listBody.Jobs)
	}

	// Account isolation: Bob gets 404 on job lookup, project jobs list, and cancel.
	requireStatus(t, callAPI(restartedRouter, bob, "GET", "/api/jobs/"+created.ID, nil, nil), 404)
	requireStatus(t, callAPI(restartedRouter, bob, "GET", "/api/projects/"+saved.ID+"/jobs", nil, nil), 404)
	requireStatus(t, callAPI(restartedRouter, bob, "POST", "/api/jobs/"+created.ID+"/cancel", nil, nil), 404)
}

func TestConcurrencyAndGlobalQueueAdmissionLimits(t *testing.T) {
	pool := poolForTest(t)
	imgRoot := t.TempDir()
	projects := project.Store{Pool: pool}
	baseRenderer := generation.NewRenderer(projects, "mock", imgRoot, filepath.Join("..", "..", "..", "public", "assets", "comic", "demo-atlas.png"), "")
	jobStore := Store{
		Pool: pool,
		Policy: Policy{
			MaxActivePerUser:  2,
			MaxGlobalQueue:    3,
			DailyLimitPerUser: 5,
		},
	}
	// Nil dispatcher keeps jobs in QUEUED so concurrency & queue backlog boundaries are deterministic.
	r := newTestRouter(t, pool, imgRoot, jobStore, baseRenderer, nil, nil)
	alice := registerUser(t, r, "alice_limit")
	bob := registerUser(t, r, "bob_limit")
	carol := registerUser(t, r, "carol_limit")
	aliceProj := saveFixtureProject(t, r, alice)
	bobProj := saveFixtureProject(t, r, bob)
	carolProj := saveFixtureProject(t, r, carol)

	aliceReq := generation.RenderRequest{Prompt: "并发测试 1", Sketch: 0, PanelID: aliceProj.Panels[0].ID}
	res1 := callAPI(r, alice, "POST", "/api/projects/"+aliceProj.ID+"/panel-jobs", aliceReq, map[string]string{"Idempotency-Key": "alice-c1"})
	requireStatus(t, res1, 202)
	var job1 Job
	_ = json.Unmarshal(res1.Body.Bytes(), &job1)
	if job1.QueuePosition != 1 {
		t.Fatalf("expected queuePosition=1, got %d", job1.QueuePosition)
	}

	res2 := callAPI(r, alice, "POST", "/api/projects/"+aliceProj.ID+"/panel-jobs", aliceReq, map[string]string{"Idempotency-Key": "alice-c2"})
	requireStatus(t, res2, 202)
	var job2 Job
	_ = json.Unmarshal(res2.Body.Bytes(), &job2)
	if job2.QueuePosition != 2 {
		t.Fatalf("expected queuePosition=2, got %d", job2.QueuePosition)
	}

	// 3rd active job for Alice hits per-user concurrency cap -> 429 with Retry-After.
	res3 := callAPI(r, alice, "POST", "/api/projects/"+aliceProj.ID+"/panel-jobs", aliceReq, map[string]string{"Idempotency-Key": "alice-c3"})
	requireStatus(t, res3, 429)
	if res3.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 concurrency limit")
	}

	// Idempotent replay of job1 STILL succeeds with 200 even while Alice is at concurrency cap!
	replay1 := callAPI(r, alice, "POST", "/api/projects/"+aliceProj.ID+"/panel-jobs", aliceReq, map[string]string{"Idempotency-Key": "alice-c1"})
	requireStatus(t, replay1, 200)

	// Bob takes the 3rd global queue slot -> 202.
	bobReq := generation.RenderRequest{Prompt: "全局排队 3", Sketch: 1, PanelID: bobProj.Panels[0].ID}
	requireStatus(t, callAPI(r, bob, "POST", "/api/projects/"+bobProj.ID+"/panel-jobs", bobReq, map[string]string{"Idempotency-Key": "bob-c1"}), 202)

	// Carol hits global queue capacity (3/3) -> 503 with Retry-After.
	carolReq := generation.RenderRequest{Prompt: "触发全局限流", Sketch: 2, PanelID: carolProj.Panels[0].ID}
	resCarol := callAPI(r, carol, "POST", "/api/projects/"+carolProj.ID+"/panel-jobs", carolReq, map[string]string{"Idempotency-Key": "carol-c1"})
	requireStatus(t, resCarol, 503)
	if resCarol.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 503 queue full")
	}

	// Alice cancels queued job1 -> 200 CANCELLED + RELEASED; repeat cancel is idempotent 200; quota & slot freed!
	cancel1 := callAPI(r, alice, "POST", "/api/jobs/"+job1.ID+"/cancel", nil, nil)
	requireStatus(t, cancel1, 200)
	var cancelled Job
	_ = json.Unmarshal(cancel1.Body.Bytes(), &cancelled)
	if cancelled.Status != StatusCancelled || cancelled.CostStatus != CostReleased || !cancelled.CancelRequested {
		t.Fatalf("unexpected cancelled job: %#v", cancelled)
	}
	// Repeat cancel returns 200 cleanly.
	requireStatus(t, callAPI(r, alice, "POST", "/api/jobs/"+job1.ID+"/cancel", nil, nil), 200)

	// Alice now has only 1 active job and 1 dailyUsed (cancelled queued job was released).
	qRes := callAPI(r, alice, "GET", "/api/jobs/quota", nil, nil)
	requireStatus(t, qRes, 200)
	var q QuotaSummary
	_ = json.Unmarshal(qRes.Body.Bytes(), &q)
	if q.ActiveJobs != 1 || q.DailyUsed != 1 || q.DailyCancelled != 1 {
		t.Fatalf("unexpected quota after queued cancel: %#v", q)
	}

	// Carol can now submit into the freed global slot -> 202.
	requireStatus(t, callAPI(r, carol, "POST", "/api/projects/"+carolProj.ID+"/panel-jobs", carolReq, map[string]string{"Idempotency-Key": "carol-c2"}), 202)
}

func TestCancelSemanticsRunningUpstreamVsPreProvider(t *testing.T) {
	pool := poolForTest(t)
	imgRoot := t.TempDir()
	projects := project.Store{Pool: pool}
	baseRenderer := generation.NewRenderer(projects, "mock", imgRoot, filepath.Join("..", "..", "..", "public", "assets", "comic", "demo-atlas.png"), "")
	jobStore := Store{Pool: pool}

	// Case A: cancel requested AFTER entering RENDERING_MODEL -> 202 CANCEL_REQUESTED, completes truthfully with cancelRequested=true.
	gatedModel := &gatedRenderer{
		inner:        baseRenderer,
		pauseAtStage: StageRenderingModel,
		entered:      make(chan struct{}),
		release:      make(chan struct{}),
	}
	runnerA := StartLocalRunner(jobStore, gatedModel)
	t.Cleanup(runnerA.Shutdown)
	rA := newTestRouter(t, pool, imgRoot, jobStore, gatedModel, runnerA, nil)
	alice := registerUser(t, rA, "alice_cancel_semantics")
	saved := saveFixtureProject(t, rA, alice)

	req := generation.RenderRequest{Prompt: "运行中取消语义验证", Sketch: 0, PanelID: saved.Panels[0].ID}
	createRes := callAPI(rA, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", req, map[string]string{"Idempotency-Key": "running-cancel-1"})
	requireStatus(t, createRes, 202)
	var runningJob Job
	_ = json.Unmarshal(createRes.Body.Bytes(), &runningJob)

	<-gatedModel.entered
	midRes := callAPI(rA, alice, "GET", "/api/jobs/"+runningJob.ID, nil, nil)
	requireStatus(t, midRes, 200)
	var mid Job
	_ = json.Unmarshal(midRes.Body.Bytes(), &mid)
	if mid.Status != StatusRunning || mid.Stage != StageRenderingModel || mid.Progress != 55 || mid.CancelCapability != CancelCapabilityRequestOnly {
		t.Fatalf("unexpected running stage snapshot: %#v", mid)
	}

	// Cancel while RUNNING -> 202 Accepted CANCEL_REQUESTED; repeat cancel -> 200 idempotent.
	cancelRunning := callAPI(rA, alice, "POST", "/api/jobs/"+runningJob.ID+"/cancel", nil, nil)
	requireStatus(t, cancelRunning, 202)
	var cancelReqJob Job
	_ = json.Unmarshal(cancelRunning.Body.Bytes(), &cancelReqJob)
	if cancelReqJob.Status != StatusCancelRequested || !cancelReqJob.CancelRequested {
		t.Fatalf("expected CANCEL_REQUESTED, got %#v", cancelReqJob)
	}
	requireStatus(t, callAPI(rA, alice, "POST", "/api/jobs/"+runningJob.ID+"/cancel", nil, nil), 200)

	// Release model -> finishes honestly as SUCCEEDED while preserving cancelRequested=true!
	close(gatedModel.release)
	done := waitForJobStatus(t, rA, alice, runningJob.ID, StatusSucceeded)
	if !done.CancelRequested || done.Result == nil || done.Progress != 100 {
		t.Fatalf("late cancel must preserve cancelRequested=true and real output: %#v", done)
	}
	// Cancelling terminal SUCCEEDED returns 409.
	requireStatus(t, callAPI(rA, alice, "POST", "/api/jobs/"+runningJob.ID+"/cancel", nil, nil), 409)

	// Case B: cancel requested during PREPARING_INPUTS (before model call) -> cleanly aborts into CANCELLED + RELEASED with 0 model calls!
	gatedPrep := &gatedRenderer{
		inner:        baseRenderer,
		pauseAtStage: StagePreparingInputs,
		entered:      make(chan struct{}),
		release:      make(chan struct{}),
	}
	runnerB := StartLocalRunner(jobStore, gatedPrep)
	t.Cleanup(runnerB.Shutdown)
	rB := newTestRouter(t, pool, imgRoot, jobStore, gatedPrep, runnerB, nil)

	createRes2 := callAPI(rB, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", req, map[string]string{"Idempotency-Key": "prep-cancel-1"})
	requireStatus(t, createRes2, 202)
	var prepJob Job
	_ = json.Unmarshal(createRes2.Body.Bytes(), &prepJob)

	<-gatedPrep.entered
	requireStatus(t, callAPI(rB, alice, "POST", "/api/jobs/"+prepJob.ID+"/cancel", nil, nil), 202)
	close(gatedPrep.release)

	aborted := waitForJobStatus(t, rB, alice, prepJob.ID, StatusCancelled)
	if gatedPrep.modelInvoked.Load() != 0 {
		t.Fatal("model must not be invoked when cancel arrived during PREPARING_INPUTS")
	}
	if aborted.CostStatus != CostReleased || aborted.EstimatedCostFen != 0 {
		t.Fatalf("expected pre-provider cancel to release cost, got %#v", aborted)
	}
}

func TestDailyBudgetAndFailureCostLedgerAndReconciliation(t *testing.T) {
	pool := poolForTest(t)
	imgRoot := t.TempDir()
	projects := project.Store{Pool: pool}
	baseRenderer := generation.NewRenderer(projects, "mock", imgRoot, filepath.Join("..", "..", "..", "public", "assets", "comic", "demo-atlas.png"), "")

	// Simulate paid "ark" mode with stub renderer (ZERO real API calls) and tight ¥0.24 daily budget (24 fen).
	stub := &countingRenderer{inner: baseRenderer, mode: "ark", fail: generation.ErrAmbiguousProvider}
	jobStore := Store{
		Pool: pool,
		Policy: Policy{
			MaxActivePerUser:  2,
			MaxGlobalQueue:    10,
			DailyLimitPerUser: 5,
			DailyBudgetFen:    24,
			PerJobArkCostFen:  12,
		},
	}
	runner := StartLocalRunner(jobStore, stub)
	t.Cleanup(runner.Shutdown)
	r := newTestRouter(t, pool, imgRoot, jobStore, stub, runner, nil)

	alice := registerUser(t, r, "alice_budget")
	saved := saveFixtureProject(t, r, alice)
	req := generation.RenderRequest{Prompt: "账本与预算测试", Sketch: 0, PanelID: saved.Panels[0].ID}

	// 1) Ambiguous timeout -> NEEDS_RECONCILIATION with UNCONFIRMED_RECONCILE and non-zero 12 fen cost!
	c1 := callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", req, map[string]string{"Idempotency-Key": "ark-ambig-1"})
	requireStatus(t, c1, 202)
	var j1 Job
	_ = json.Unmarshal(c1.Body.Bytes(), &j1)
	reconcileJob := waitForJobStatus(t, r, alice, j1.ID, StatusNeedsReconciliation)
	if reconcileJob.CostStatus != CostUnconfirmedReconcile || reconcileJob.EstimatedCostFen != 12 || reconcileJob.FailureCategory != FailureTimeoutAmbiguous {
		t.Fatalf("ambiguous timeout must not zero out cost: %#v", reconcileJob)
	}

	// 2) Provider error -> FAILED with FAILED_POTENTIAL_COST and 12 fen cost!
	stub.fail = errors.New("模拟上游 HTTP 500")
	c2 := callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", req, map[string]string{"Idempotency-Key": "ark-fail-2"})
	requireStatus(t, c2, 202)
	var j2 Job
	_ = json.Unmarshal(c2.Body.Bytes(), &j2)
	failedJob := waitForJobStatus(t, r, alice, j2.ID, StatusFailed)
	if failedJob.CostStatus != CostFailedPotential || failedJob.EstimatedCostFen != 12 || failedJob.FailureCategory != FailureProviderError {
		t.Fatalf("failed paid call must preserve potential cost: %#v", failedJob)
	}

	// Quota summary reflects 24 fen spend and 2 unconfirmed cost jobs!
	qRes := callAPI(r, alice, "GET", "/api/jobs/quota", nil, nil)
	requireStatus(t, qRes, 200)
	var q QuotaSummary
	_ = json.Unmarshal(qRes.Body.Bytes(), &q)
	if q.DailyUsed != 2 || q.DailyReconcile != 1 || q.DailyFailed != 1 || q.EstimatedSpendFen != 24 || q.UnconfirmedCostJobs != 2 {
		t.Fatalf("unexpected ledger summary: %#v", q)
	}

	// 3) 3rd paid attempt exceeds ¥0.24 daily budget -> 429 DAILY_BUDGET_EXCEEDED!
	c3 := callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", req, map[string]string{"Idempotency-Key": "ark-over-budget"})
	requireStatus(t, c3, 429)
	if !strings.Contains(c3.Body.String(), "DAILY_BUDGET_EXCEEDED") {
		t.Fatalf("expected DAILY_BUDGET_EXCEEDED, got: %s", c3.Body.String())
	}
}

func TestRestartRecoveryInterruptedRunningAndStaleQueued(t *testing.T) {
	pool := poolForTest(t)
	imgRoot := t.TempDir()
	projects := project.Store{Pool: pool}
	baseRenderer := generation.NewRenderer(projects, "mock", imgRoot, filepath.Join("..", "..", "..", "public", "assets", "comic", "demo-atlas.png"), "")
	jobStore := Store{Pool: pool}

	r := newTestRouter(t, pool, imgRoot, jobStore, baseRenderer, nil, nil)
	alice := registerUser(t, r, "alice_recovery")
	saved := saveFixtureProject(t, r, alice)
	panelID := saved.Panels[0].ID

	req := generation.RenderRequest{Prompt: "中断恢复测试", Sketch: 2, PanelID: panelID}
	// 1) Mock running job interrupted -> FAILED.
	mockJob, created, err := jobStore.CreateOrReplay(context.Background(), alice.User.ID, saved.ID, req, "recover-running-mock", "mock")
	if err != nil || !created {
		t.Fatalf("create mockJob: %v", err)
	}
	if _, ok, err := jobStore.Claim(context.Background(), mockJob.ID); err != nil || !ok {
		t.Fatalf("claim mockJob: ok=%v err=%v", ok, err)
	}

	// 2) Paid Ark job interrupted mid-RENDERING_MODEL -> NEEDS_RECONCILIATION with non-zero cost!
	arkJob, created, err := jobStore.CreateOrReplay(context.Background(), alice.User.ID, saved.ID, req, "recover-running-ark", "ark")
	if err != nil || !created {
		t.Fatalf("create arkJob: %v", err)
	}
	if _, ok, err := jobStore.Claim(context.Background(), arkJob.ID); err != nil || !ok {
		t.Fatalf("claim arkJob: ok=%v err=%v", ok, err)
	}
	if _, err := jobStore.UpdateStage(context.Background(), arkJob.ID, StageRenderingModel, 55); err != nil {
		t.Fatal(err)
	}

	// Simulate process restart recovery.
	n, err := jobStore.RecoverInterruptedRunning(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("expected 2 interrupted jobs recovered, got n=%d err=%v", n, err)
	}
	gotMock, err := jobStore.Get(context.Background(), alice.User.ID, mockJob.ID)
	if err != nil || gotMock.Status != StatusFailed || gotMock.FailureCategory != FailureProcessRestart {
		t.Fatalf("expected mock job FAILED, got %#v err=%v", gotMock, err)
	}
	gotArk, err := jobStore.Get(context.Background(), alice.User.ID, arkJob.ID)
	if err != nil || gotArk.Status != StatusNeedsReconciliation || gotArk.CostStatus != CostUnconfirmedReconcile || gotArk.EstimatedCostFen != 12 {
		t.Fatalf("expected ark mid-model job NEEDS_RECONCILIATION with preserved cost, got %#v err=%v", gotArk, err)
	}

	// Simulate an orphaned QUEUED job that missed Redis dispatch.
	staleJob, created, err := jobStore.CreateOrReplay(context.Background(), alice.User.ID, saved.ID, req, "recover-stale-1", "mock")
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

func TestRedisBurstRateLimiter(t *testing.T) {
	pool := poolForTest(t)
	cacheAddr := strings.TrimSpace(os.Getenv("REDIS_CACHE_ADDR"))
	if cacheAddr == "" {
		cacheAddr = "127.0.0.1:16380"
	}
	prefix := "test:rl:" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	limiter, err := NewRedisRateLimiter(context.Background(), cacheAddr, prefix)
	if err != nil {
		t.Skipf("Redis cache at %s unavailable (%v); start Redis cache to run rate limit test", cacheAddr, err)
	}
	t.Cleanup(func() { _ = limiter.Close() })

	imgRoot := t.TempDir()
	projects := project.Store{Pool: pool}
	baseRenderer := generation.NewRenderer(projects, "mock", imgRoot, filepath.Join("..", "..", "..", "public", "assets", "comic", "demo-atlas.png"), "")
	jobStore := Store{
		Pool: pool,
		Policy: Policy{
			MaxActivePerUser:   5,
			MaxGlobalQueue:     20,
			DailyLimitPerUser:  20,
			RateLimitPerMinute: 2,
		},
	}
	r := newTestRouter(t, pool, imgRoot, jobStore, baseRenderer, nil, limiter)
	alice := registerUser(t, r, "alice_ratelimit")
	saved := saveFixtureProject(t, r, alice)
	req := generation.RenderRequest{Prompt: "突发频率限制测试", Sketch: 0, PanelID: saved.Panels[0].ID}

	requireStatus(t, callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", req, map[string]string{"Idempotency-Key": "rl-1"}), 202)
	requireStatus(t, callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", req, map[string]string{"Idempotency-Key": "rl-2"}), 202)

	// 3rd distinct request within the same minute -> 429 RATE_LIMITED!
	r3 := callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", req, map[string]string{"Idempotency-Key": "rl-3"})
	requireStatus(t, r3, 429)
	if !strings.Contains(r3.Body.String(), "RATE_LIMITED") || r3.Header().Get("Retry-After") == "" {
		t.Fatalf("expected 429 RATE_LIMITED with Retry-After, got status=%d body=%s", r3.Code, r3.Body.String())
	}

	// Idempotent replay of rl-1 bypasses burst limiter cleanly -> 200 OK!
	requireStatus(t, callAPI(r, alice, "POST", "/api/projects/"+saved.ID+"/panel-jobs", req, map[string]string{"Idempotency-Key": "rl-1"}), 200)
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

	r := newTestRouter(t, pool, imgRoot, jobStore, renderer, runner, nil)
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
	if done.Result == nil || done.Result.ID == "" || done.Progress != 100 || done.Stage != StageCompleted {
		t.Fatalf("expected completed job with resultImage from Asynq worker, got %#v", done)
	}
	imgBytes, err := os.ReadFile(filepath.Join(imgRoot, alice.User.ID, done.Result.ID+".jpg"))
	if err != nil {
		t.Fatalf("expected JPEG file on disk: %v", err)
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(imgBytes)); err != nil {
		t.Fatalf("invalid JPEG output: %v", err)
	}
	requireStatus(t, callAPI(r, alice, "GET", "/api/panel-images/"+alice.User.ID+"/"+done.Result.ID, nil, nil), 200)
}
