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

type Store struct {
	Pool *pgxpool.Pool
}

const jobColumns = `id::text, owner_id::text, project_id::text, panel_id::text, kind, status, idempotency_key, input_snapshot, result_image, error_message, attempts, created_at, updated_at, finished_at`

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
		&job.IdempotencyKey,
		&inputRaw,
		&resultRaw,
		&job.ErrorMessage,
		&job.Attempts,
		&job.CreatedAt,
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
	return job, nil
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
	return job, err == nil, err
}

// CreateOrReplay persists a QUEUED job atomically or replays an identical idempotent request.
func (s Store) CreateOrReplay(ctx context.Context, owner, projectID string, rawInput generation.RenderRequest, idempotencyKey string) (Job, bool, error) {
	if !validUUID(owner) || !validUUID(projectID) || !validUUID(rawInput.PanelID) {
		return Job{}, false, ErrNotFound
	}
	if !validIdempotencyKey(idempotencyKey) {
		return Job{}, false, ErrInvalidKey
	}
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

	id := uuid.NewString()
	tag, err := tx.Exec(ctx, `
		INSERT INTO generation_job(
			id, owner_id, project_id, panel_id, kind, status, idempotency_key, request_hash, input_snapshot
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (owner_id, idempotency_key) DO NOTHING`,
		id, owner, projectID, input.PanelID, KindPanelRender, StatusQueued, idempotencyKey, reqHash, inputJSON,
	)
	if err != nil {
		return Job{}, false, err
	}

	if tag.RowsAffected() == 1 {
		job, err := scanJob(tx.QueryRow(ctx, `SELECT `+jobColumns+` FROM generation_job WHERE id = $1`, id))
		if err != nil {
			return Job{}, false, err
		}
		return job, true, tx.Commit(ctx)
	}

	var existingHash string
	err = tx.QueryRow(ctx, `
		SELECT request_hash
		FROM generation_job
		WHERE owner_id = $1 AND idempotency_key = $2
		FOR SHARE`, owner, idempotencyKey).Scan(&existingHash)
	if err != nil {
		return Job{}, false, err
	}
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
	return job, false, tx.Commit(ctx)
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
	return list, rows.Err()
}

// Claim atomically transitions a QUEUED job to RUNNING so workers execute each job at most once.
func (s Store) Claim(ctx context.Context, jobID string) (Job, bool, error) {
	if !validUUID(jobID) {
		return Job{}, false, nil
	}
	job, err := scanJob(s.Pool.QueryRow(ctx, `
		UPDATE generation_job
		SET status = $2, attempts = attempts + 1, updated_at = clock_timestamp()
		WHERE id = $1 AND status = $3
		RETURNING `+jobColumns, jobID, StatusRunning, StatusQueued))
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, false, nil
	}
	if err != nil {
		return Job{}, false, err
	}
	return job, true, nil
}

func (s Store) Complete(ctx context.Context, jobID string, result *project.GeneratedImage) error {
	resultJSON, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `
		UPDATE generation_job
		SET status = $2, result_image = $3, error_message = '', updated_at = clock_timestamp(), finished_at = clock_timestamp()
		WHERE id = $1 AND status = $4`, jobID, StatusSucceeded, resultJSON, StatusRunning)
	return err
}

func (s Store) Fail(ctx context.Context, jobID, message string) error {
	if message == "" {
		message = "任务执行失败，请重试。"
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE generation_job
		SET status = $2, error_message = $3, updated_at = clock_timestamp(), finished_at = clock_timestamp()
		WHERE id = $1 AND status = $4`, jobID, StatusFailed, message, StatusRunning)
	return err
}

func (s Store) Cancel(ctx context.Context, owner, jobID string) (Job, error) {
	if !validUUID(owner) || !validUUID(jobID) {
		return Job{}, ErrNotFound
	}
	job, err := scanJob(s.Pool.QueryRow(ctx, `
		UPDATE generation_job
		SET status = $3, error_message = '已取消排队任务。', updated_at = clock_timestamp(), finished_at = clock_timestamp()
		WHERE id = $1 AND owner_id = $2 AND status = $4
		RETURNING `+jobColumns, jobID, owner, StatusCancelled, StatusQueued))
	if err == nil {
		return job, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Job{}, err
	}
	existing, lookupErr := s.Get(ctx, owner, jobID)
	if lookupErr != nil {
		return Job{}, lookupErr
	}
	return existing, ErrNotCancellable
}

// RecoverInterruptedRunning marks any RUNNING jobs left behind by a previous crashed process as FAILED.
func (s Store) RecoverInterruptedRunning(ctx context.Context) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE generation_job
		SET status = $1,
			error_message = '服务重启中断了进行中的任务，请核对后重新发起。',
			updated_at = clock_timestamp(),
			finished_at = clock_timestamp()
		WHERE status = $2`, StatusFailed, StatusRunning)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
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
