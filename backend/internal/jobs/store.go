package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/generation"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const admissionLockID int64 = 74190231

type Store struct {
	Pool   *pgxpool.Pool
	Policy Policy
}

type CancelOutcome int

const (
	CancelOutcomeCancelled CancelOutcome = iota
	CancelOutcomeRequested
	CancelOutcomeAlready
)

const jobColumns = `id::text, owner_id::text, project_id::text, panel_id::text, kind, status, stage, progress, provider_mode, cancel_requested, estimated_cost_fen, cost_status, failure_category, max_retries, idempotency_key, input_snapshot, result_image, error_message, attempts, created_at, started_at, updated_at, finished_at`

func scanJob(row pgx.Row) (Job, error) {
	var job Job
	var inputRaw []byte
	var resultRaw []byte
	err := row.Scan(
		&job.ID,
		&job.OwnerID,
		&job.ProjectID,
		&job.PanelID,
		&job.Kind,
		&job.Status,
		&job.Stage,
		&job.Progress,
		&job.ProviderMode,
		&job.CancelRequested,
		&job.EstimatedCostFen,
		&job.CostStatus,
		&job.FailureCategory,
		&job.MaxRetries,
		&job.IdempotencyKey,
		&inputRaw,
		&resultRaw,
		&job.ErrorMessage,
		&job.Attempts,
		&job.CreatedAt,
		&job.StartedAt,
		&job.UpdatedAt,
		&job.FinishedAt,
	)
	if err != nil {
		return Job{}, err
	}
	if err := json.Unmarshal(inputRaw, &job.Input); err != nil {
		return Job{}, err
	}
	if len(resultRaw) > 0 && string(resultRaw) != "null" {
		var img project.GeneratedImage
		if err := json.Unmarshal(resultRaw, &img); err != nil {
			return Job{}, err
		}
		job.Result = &img
	}
	decorateJob(&job)
	return job, nil
}

func (s Store) attachQueuePosition(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, job *Job) {
	if job == nil || job.Status != StatusQueued {
		return
	}
	var pos int
	if err := q.QueryRow(ctx, `
		SELECT COUNT(*)::int
		FROM generation_job
		WHERE status = $1 AND (created_at < $2 OR (created_at = $2 AND id <= $3::uuid))`,
		StatusQueued, job.CreatedAt, job.ID).Scan(&pos); err == nil && pos > 0 {
		job.QueuePosition = pos
	}
}

// OwnsPanel reports whether owner owns both projectID and panelID.
func (s Store) OwnsPanel(ctx context.Context, owner, projectID, panelID string) (bool, error) {
	if !validUUID(owner) || !validUUID(projectID) || !validUUID(panelID) {
		return false, nil
	}
	var exists bool
	err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM comic_panel p
			JOIN comic_project c ON c.id = p.project_id
			WHERE c.id = $1 AND c.owner_id = $2 AND p.id = $3
		)`, projectID, owner, panelID).Scan(&exists)
	return exists, err
}

// FindByIdempotencyKey looks up an existing job by (owner, idempotencyKey) and validates request hash match.
func (s Store) FindByIdempotencyKey(ctx context.Context, owner, projectID string, rawInput generation.RenderRequest, idempotencyKey string) (Job, bool, error) {
	if !validUUID(owner) || !validUUID(projectID) || !validUUID(rawInput.PanelID) {
		return Job{}, false, ErrNotFound
	}
	if !validIdempotencyKey(idempotencyKey) {
		return Job{}, false, ErrInvalidKey
	}
	input := normalizeRequest(projectID, rawInput)
	reqHash := hashRequest(input)

	var existingHash string
	err := s.Pool.QueryRow(ctx, `
		SELECT request_hash
		FROM generation_job
		WHERE owner_id = $1 AND idempotency_key = $2`, owner, idempotencyKey).Scan(&existingHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, false, nil
	}
	if err != nil {
		return Job{}, false, err
	}
	if existingHash != reqHash {
		return Job{}, false, ErrIdempotencyConflict
	}
	job, err := scanJob(s.Pool.QueryRow(ctx, `
		SELECT `+jobColumns+`
		FROM generation_job
		WHERE owner_id = $1 AND idempotency_key = $2`, owner, idempotencyKey))
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, false, nil
	}
	if err == nil {
		s.attachQueuePosition(ctx, s.Pool, &job)
	}
	return job, err == nil, err
}

// CreateOrReplay atomically enforces admission limits and persists a QUEUED job,
// or replays an identical idempotent request without consuming extra quota.
func (s Store) CreateOrReplay(ctx context.Context, owner, projectID string, rawInput generation.RenderRequest, idempotencyKey, providerMode string) (Job, bool, error) {
	if !validUUID(owner) || !validUUID(projectID) || !validUUID(rawInput.PanelID) {
		return Job{}, false, ErrNotFound
	}
	if !validIdempotencyKey(idempotencyKey) {
		return Job{}, false, ErrInvalidKey
	}
	if providerMode != "ark" {
		providerMode = "mock"
	}
	policy := s.Policy.normalized(providerMode)
	input := normalizeRequest(projectID, rawInput)
	reqHash := hashRequest(input)
	inputJSON, err := json.Marshal(input)
	if err != nil {
		return Job{}, false, err
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Job{}, false, err
	}
	defer tx.Rollback(context.Background())

	var panelExists bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM comic_panel p
			JOIN comic_project c ON c.id = p.project_id
			WHERE c.id = $1 AND c.owner_id = $2 AND p.id = $3
		)`, projectID, owner, input.PanelID).Scan(&panelExists)
	if err != nil {
		return Job{}, false, err
	}
	if !panelExists {
		return Job{}, false, ErrNotFound
	}

	// Serialize admission decisions across concurrent callers inside PostgreSQL.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, admissionLockID); err != nil {
		return Job{}, false, err
	}

	// Idempotent replay succeeds even if user is currently at concurrency/quota limit.
	var existingHash string
	err = tx.QueryRow(ctx, `
		SELECT request_hash
		FROM generation_job
		WHERE owner_id = $1 AND idempotency_key = $2`, owner, idempotencyKey).Scan(&existingHash)
	if err == nil {
		if existingHash != reqHash {
			return Job{}, false, ErrIdempotencyConflict
		}
		job, err := scanJob(tx.QueryRow(ctx, `
			SELECT `+jobColumns+`
			FROM generation_job
			WHERE owner_id = $1 AND idempotency_key = $2`, owner, idempotencyKey))
		if err != nil {
			return Job{}, false, err
		}
		s.attachQueuePosition(ctx, tx, &job)
		return job, false, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Job{}, false, err
	}

	dayStart := utcDayStart(time.Now())
	var globalActive, userActive, userDailyUsed, globalDailySpendFen int
	err = tx.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE status IN ('QUEUED', 'RUNNING', 'CANCEL_REQUESTED'))::int,
			COUNT(*) FILTER (WHERE owner_id = $1 AND status IN ('QUEUED', 'RUNNING', 'CANCEL_REQUESTED'))::int,
			COUNT(*) FILTER (WHERE owner_id = $1 AND created_at >= $2 AND cost_status <> 'RELEASED' AND status <> 'CANCELLED')::int,
			COALESCE(SUM(estimated_cost_fen) FILTER (WHERE created_at >= $2 AND provider_mode = 'ark' AND cost_status IN ('RESERVED', 'ESTIMATED_BILLED', 'FAILED_POTENTIAL_COST', 'UNCONFIRMED_RECONCILE')), 0)::int
		FROM generation_job`, owner, dayStart).Scan(&globalActive, &userActive, &userDailyUsed, &globalDailySpendFen)
	if err != nil {
		return Job{}, false, err
	}

	if globalActive >= policy.MaxGlobalQueue {
		return Job{}, false, ErrGlobalQueueFull
	}
	if userActive >= policy.MaxActivePerUser {
		return Job{}, false, ErrUserConcurrencyLimit
	}
	if userDailyUsed >= policy.DailyLimitPerUser {
		return Job{}, false, ErrDailyQuotaExceeded
	}
	costFen := policy.EstimateFen(providerMode)
	costStatus := CostZeroMock
	if providerMode == "ark" {
		costStatus = CostReserved
		if policy.DailyBudgetFen > 0 && globalDailySpendFen+costFen > policy.DailyBudgetFen {
			return Job{}, false, ErrDailyBudgetExceeded
		}
	}

	id := uuid.NewString()
	_, err = tx.Exec(ctx, `
		INSERT INTO generation_job(
			id, owner_id, project_id, panel_id, kind, status, stage, progress,
			provider_mode, estimated_cost_fen, cost_status, max_retries,
			idempotency_key, request_hash, input_snapshot
		) VALUES ($1, $2, $3, $4, $5, $6, $7, 0, $8, $9, $10, 0, $11, $12, $13)`,
		id, owner, projectID, input.PanelID, KindPanelRender, StatusQueued, StageQueued,
		providerMode, costFen, costStatus,
		idempotencyKey, reqHash, inputJSON,
	)
	if err != nil {
		return Job{}, false, err
	}
	job, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM generation_job WHERE id = $1`, id))
	if err != nil {
		return Job{}, false, err
	}
	s.attachQueuePosition(ctx, tx, &job)
	return job, true, tx.Commit(ctx)
}

func (s Store) Get(ctx context.Context, owner, jobID string) (Job, error) {
	if !validUUID(owner) || !validUUID(jobID) {
		return Job{}, ErrNotFound
	}
	job, err := scanJob(s.Pool.QueryRow(ctx, `
		SELECT `+jobColumns+`
		FROM generation_job
		WHERE id = $1 AND owner_id = $2`, jobID, owner))
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	if err == nil {
		s.attachQueuePosition(ctx, s.Pool, &job)
	}
	return job, err
}

func (s Store) ListByProject(ctx context.Context, owner, projectID, panelID string, limit int) ([]Job, error) {
	if !validUUID(owner) || !validUUID(projectID) {
		return nil, ErrNotFound
	}
	if panelID != "" && !validUUID(panelID) {
		return nil, ErrNotFound
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	var ownsProject bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM comic_project WHERE id = $1 AND owner_id = $2)`, projectID, owner).Scan(&ownsProject); err != nil {
		return nil, err
	}
	if !ownsProject {
		return nil, ErrNotFound
	}

	var (
		rows pgx.Rows
		err  error
	)
	if panelID != "" {
		rows, err = s.Pool.Query(ctx, `
			SELECT `+jobColumns+`
			FROM generation_job
			WHERE owner_id = $1 AND project_id = $2 AND panel_id = $3
			ORDER BY created_at DESC, id DESC
			LIMIT $4`, owner, projectID, panelID, limit)
	} else {
		rows, err = s.Pool.Query(ctx, `
			SELECT `+jobColumns+`
			FROM generation_job
			WHERE owner_id = $1 AND project_id = $2
			ORDER BY created_at DESC, id DESC
			LIMIT $3`, owner, projectID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Job{}
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, job)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range list {
		s.attachQueuePosition(ctx, s.Pool, &list[i])
	}
	return list, nil
}

// Claim atomically transitions a QUEUED job to RUNNING so workers execute each job at most once.
func (s Store) Claim(ctx context.Context, jobID string) (Job, bool, error) {
	if !validUUID(jobID) {
		return Job{}, false, nil
	}
	job, err := scanJob(s.Pool.QueryRow(ctx, `
		UPDATE generation_job
		SET status = $2,
			stage = $3,
			progress = 15,
			attempts = attempts + 1,
			started_at = COALESCE(started_at, clock_timestamp()),
			updated_at = clock_timestamp()
		WHERE id = $1 AND status = $4
		RETURNING `+jobColumns, jobID, StatusRunning, StagePreparingInputs, StatusQueued))
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, false, nil
	}
	if err != nil {
		return Job{}, false, err
	}
	return job, true, nil
}

// UpdateStage persists real execution stage progress and reports whether cancel_requested is set.
func (s Store) UpdateStage(ctx context.Context, jobID, stage string, progress int) (bool, error) {
	var cancelRequested bool
	err := s.Pool.QueryRow(ctx, `
		UPDATE generation_job
		SET stage = $2, progress = $3, updated_at = clock_timestamp()
		WHERE id = $1 AND status IN ('RUNNING', 'CANCEL_REQUESTED')
		RETURNING cancel_requested`, jobID, stage, progress).Scan(&cancelRequested)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return cancelRequested, err
}

// Complete persists a succeeded render even if cancel was requested late (never hides a real render).
func (s Store) Complete(ctx context.Context, jobID string, result *project.GeneratedImage) error {
	resultJSON, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `
		UPDATE generation_job
		SET status = $2,
			stage = $3,
			progress = 100,
			result_image = $4,
			cost_status = CASE WHEN provider_mode = 'ark' THEN $5 ELSE $6 END,
			failure_category = '',
			error_message = '',
			updated_at = clock_timestamp(),
			finished_at = clock_timestamp()
		WHERE id = $1 AND status IN ('RUNNING', 'CANCEL_REQUESTED')`,
		jobID, StatusSucceeded, StageCompleted, resultJSON, CostEstimatedBilled, CostZeroMock)
	return err
}

// CancelBeforeProvider cleanly marks an in-flight job CANCELLED when aborted before hitting the upstream provider.
func (s Store) CancelBeforeProvider(ctx context.Context, jobID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE generation_job
		SET status = $2,
			stage = $3,
			cancel_requested = true,
			cost_status = $4,
			estimated_cost_fen = 0,
			failure_category = '',
			error_message = '已在调用生成服务前取消任务，未产生模型费用。',
			updated_at = clock_timestamp(),
			finished_at = clock_timestamp()
		WHERE id = $1 AND status IN ('RUNNING', 'CANCEL_REQUESTED')`,
		jobID, StatusCancelled, StageCancelled, CostReleased)
	return err
}

// Fail persists either a definitive FAILED state or NEEDS_RECONCILIATION with honest cost accounting.
func (s Store) Fail(ctx context.Context, jobID, message, failureCategory, costStatus string) error {
	if message == "" {
		message = "任务执行失败，请重试。"
	}
	targetStatus := StatusFailed
	targetStage := StageFailed
	if costStatus == CostUnconfirmedReconcile {
		targetStatus = StatusNeedsReconciliation
		targetStage = StageNeedsReconciliation
	}
	if costStatus == "" {
		costStatus = CostZeroMock
	}
	zeroCost := costStatus == CostReleased || costStatus == CostZeroMock
	_, err := s.Pool.Exec(ctx, `
		UPDATE generation_job
		SET status = $2,
			stage = $3,
			cost_status = $4,
			estimated_cost_fen = CASE WHEN $5 THEN 0 ELSE estimated_cost_fen END,
			failure_category = $6,
			error_message = $7,
			updated_at = clock_timestamp(),
			finished_at = clock_timestamp()
		WHERE id = $1 AND status IN ('RUNNING', 'CANCEL_REQUESTED')`,
		jobID, targetStatus, targetStage, costStatus, zeroCost, failureCategory, message)
	return err
}

// Cancel distinguishes immediate queued cancellation from non-cancellable in-flight upstream work.
func (s Store) Cancel(ctx context.Context, owner, jobID string) (Job, CancelOutcome, error) {
	if !validUUID(owner) || !validUUID(jobID) {
		return Job{}, 0, ErrNotFound
	}
	// 1) Immediate cancellation if still QUEUED (releases quota and zeroes cost).
	job, err := scanJob(s.Pool.QueryRow(ctx, `
		UPDATE generation_job
		SET status = $3,
			stage = $4,
			cancel_requested = true,
			cost_status = $5,
			estimated_cost_fen = 0,
			error_message = '已取消排队任务，未调用生成服务。',
			updated_at = clock_timestamp(),
			finished_at = clock_timestamp()
		WHERE id = $1 AND owner_id = $2 AND status = $6
		RETURNING `+jobColumns, jobID, owner, StatusCancelled, StageCancelled, CostReleased, StatusQueued))
	if err == nil {
		return job, CancelOutcomeCancelled, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Job{}, 0, err
	}

	// 2) If already RUNNING, record cancel_requested honestly without pretending upstream stopped.
	job, err = scanJob(s.Pool.QueryRow(ctx, `
		UPDATE generation_job
		SET status = $3,
			cancel_requested = true,
			updated_at = clock_timestamp()
		WHERE id = $1 AND owner_id = $2 AND status = $4
		RETURNING `+jobColumns, jobID, owner, StatusCancelRequested, StatusRunning))
	if err == nil {
		return job, CancelOutcomeRequested, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Job{}, 0, err
	}

	// 3) Check current state for idempotent repeat cancel or terminal 409.
	existing, lookupErr := s.Get(ctx, owner, jobID)
	if lookupErr != nil {
		return Job{}, 0, lookupErr
	}
	if existing.Status == StatusCancelled || existing.Status == StatusCancelRequested {
		return existing, CancelOutcomeAlready, nil
	}
	return existing, 0, ErrNotCancellable
}

// RecoverInterruptedRunning marks crashed in-flight jobs honestly:
// paid Ark jobs interrupted mid-model call enter NEEDS_RECONCILIATION with unconfirmed cost;
// mock or pre-model jobs fail cleanly without hiding cost facts.
func (s Store) RecoverInterruptedRunning(ctx context.Context) (int64, error) {
	tag1, err := s.Pool.Exec(ctx, `
		UPDATE generation_job
		SET status = $1,
			stage = $2,
			cost_status = $3,
			failure_category = $4,
			error_message = '服务重启中断了已发往火山方舟的任务，上游是否扣费待核对，请先核对方舟用量再决定是否重试。',
			updated_at = clock_timestamp(),
			finished_at = clock_timestamp()
		WHERE status IN ('RUNNING', 'CANCEL_REQUESTED')
		  AND provider_mode = 'ark'
		  AND stage = 'RENDERING_MODEL'`,
		StatusNeedsReconciliation, StageNeedsReconciliation, CostUnconfirmedReconcile, FailureProcessRestart)
	if err != nil {
		return 0, err
	}
	tag2, err := s.Pool.Exec(ctx, `
		UPDATE generation_job
		SET status = $1,
			stage = $2,
			cost_status = CASE
				WHEN provider_mode = 'ark' AND stage = 'PREPARING_INPUTS' THEN $3
				WHEN provider_mode = 'ark' THEN $4
				ELSE $5
			END,
			estimated_cost_fen = CASE
				WHEN provider_mode = 'ark' AND stage = 'PREPARING_INPUTS' THEN 0
				ELSE estimated_cost_fen
			END,
			failure_category = $6,
			error_message = '服务重启中断了进行中的任务，已有分镜未受影响，请核对后重新发起。',
			updated_at = clock_timestamp(),
			finished_at = clock_timestamp()
		WHERE status IN ('RUNNING', 'CANCEL_REQUESTED')`,
		StatusFailed, StageFailed, CostReleased, CostFailedPotential, CostZeroMock, FailureProcessRestart)
	if err != nil {
		return tag1.RowsAffected(), err
	}
	return tag1.RowsAffected() + tag2.RowsAffected(), nil
}

// ListStaleQueued returns QUEUED jobs older than the given age so the recovery loop can re-enqueue them.
func (s Store) ListStaleQueued(ctx context.Context, olderThan time.Duration, limit int) ([]string, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	cutoff := time.Now().Add(-olderThan)
	rows, err := s.Pool.Query(ctx, `
		SELECT id::text
		FROM generation_job
		WHERE status = $1 AND updated_at <= $2
		ORDER BY updated_at ASC
		LIMIT $3`, StatusQueued, cutoff, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Quota returns live per-user and global admission/cost ledger stats for the current UTC day.
func (s Store) Quota(ctx context.Context, owner, providerMode, queueBackend string) (QuotaSummary, error) {
	if !validUUID(owner) {
		return QuotaSummary{}, ErrNotFound
	}
	policy := s.Policy.normalized(providerMode)
	dayStart := utcDayStart(time.Now())
	summary := QuotaSummary{
		Mode:               providerMode,
		Queue:              queueBackend,
		MaxActivePerUser:   policy.MaxActivePerUser,
		MaxGlobalQueue:     policy.MaxGlobalQueue,
		DailyLimit:         policy.DailyLimitPerUser,
		DailyBudgetFen:     policy.DailyBudgetFen,
		PerJobEstimateFen:  policy.EstimateFen(providerMode),
		RateLimitPerMinute: policy.RateLimitPerMinute,
	}
	err := s.Pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE owner_id = $1 AND status IN ('QUEUED', 'RUNNING', 'CANCEL_REQUESTED'))::int,
			COUNT(*) FILTER (WHERE status IN ('QUEUED', 'RUNNING', 'CANCEL_REQUESTED'))::int,
			COUNT(*) FILTER (WHERE owner_id = $1 AND created_at >= $2 AND cost_status <> 'RELEASED' AND status <> 'CANCELLED')::int,
			COUNT(*) FILTER (WHERE owner_id = $1 AND created_at >= $2 AND status = 'SUCCEEDED')::int,
			COUNT(*) FILTER (WHERE owner_id = $1 AND created_at >= $2 AND status = 'FAILED')::int,
			COUNT(*) FILTER (WHERE owner_id = $1 AND created_at >= $2 AND status = 'CANCELLED')::int,
			COUNT(*) FILTER (WHERE owner_id = $1 AND created_at >= $2 AND status = 'NEEDS_RECONCILIATION')::int,
			COALESCE(SUM(estimated_cost_fen) FILTER (WHERE owner_id = $1 AND created_at >= $2 AND cost_status IN ('RESERVED', 'ESTIMATED_BILLED', 'FAILED_POTENTIAL_COST', 'UNCONFIRMED_RECONCILE')), 0)::int,
			COUNT(*) FILTER (WHERE owner_id = $1 AND created_at >= $2 AND cost_status IN ('FAILED_POTENTIAL_COST', 'UNCONFIRMED_RECONCILE'))::int
		FROM generation_job`, owner, dayStart).Scan(
		&summary.ActiveJobs,
		&summary.GlobalQueuedJobs,
		&summary.DailyUsed,
		&summary.DailySucceeded,
		&summary.DailyFailed,
		&summary.DailyCancelled,
		&summary.DailyReconcile,
		&summary.EstimatedSpendFen,
		&summary.UnconfirmedCostJobs,
	)
	return summary, err
}

func utcDayStart(now time.Time) time.Time {
	u := now.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}
