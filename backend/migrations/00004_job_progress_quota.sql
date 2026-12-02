-- +goose Up
ALTER TABLE generation_job
  DROP CONSTRAINT generation_job_status_check;

ALTER TABLE generation_job
  ADD CONSTRAINT generation_job_status_check
  CHECK (status IN ('QUEUED', 'RUNNING', 'CANCEL_REQUESTED', 'SUCCEEDED', 'FAILED', 'CANCELLED', 'NEEDS_RECONCILIATION'));

ALTER TABLE generation_job
  ADD COLUMN stage varchar(32) NOT NULL DEFAULT 'QUEUED'
    CHECK (stage IN ('QUEUED', 'PREPARING_INPUTS', 'RENDERING_MODEL', 'PERSISTING_ASSET', 'COMPLETED', 'FAILED', 'CANCELLED', 'NEEDS_RECONCILIATION')),
  ADD COLUMN progress smallint NOT NULL DEFAULT 0 CHECK (progress >= 0 AND progress <= 100),
  ADD COLUMN provider_mode varchar(16) NOT NULL DEFAULT 'mock' CHECK (provider_mode IN ('mock', 'ark')),
  ADD COLUMN cancel_requested boolean NOT NULL DEFAULT false,
  ADD COLUMN estimated_cost_fen integer NOT NULL DEFAULT 0 CHECK (estimated_cost_fen >= 0),
  ADD COLUMN cost_status varchar(32) NOT NULL DEFAULT 'ZERO_MOCK'
    CHECK (cost_status IN ('ZERO_MOCK', 'RESERVED', 'ESTIMATED_BILLED', 'FAILED_POTENTIAL_COST', 'RELEASED', 'UNCONFIRMED_RECONCILE')),
  ADD COLUMN failure_category varchar(32) NOT NULL DEFAULT '',
  ADD COLUMN max_retries smallint NOT NULL DEFAULT 0 CHECK (max_retries >= 0),
  ADD COLUMN started_at timestamptz;

UPDATE generation_job
SET
  stage = CASE status
    WHEN 'SUCCEEDED' THEN 'COMPLETED'
    WHEN 'FAILED' THEN 'FAILED'
    WHEN 'CANCELLED' THEN 'CANCELLED'
    WHEN 'RUNNING' THEN 'RENDERING_MODEL'
    ELSE 'QUEUED'
  END,
  progress = CASE status
    WHEN 'SUCCEEDED' THEN 100
    WHEN 'RUNNING' THEN 55
    ELSE 0
  END,
  provider_mode = COALESCE(NULLIF(result_image->>'source', ''), 'mock'),
  cost_status = CASE
    WHEN COALESCE(result_image->>'source', '') = 'ark' AND status = 'SUCCEEDED' THEN 'ESTIMATED_BILLED'
    WHEN COALESCE(result_image->>'source', '') = 'ark' AND status = 'FAILED' THEN 'FAILED_POTENTIAL_COST'
    WHEN status = 'CANCELLED' THEN 'RELEASED'
    ELSE 'ZERO_MOCK'
  END,
  estimated_cost_fen = CASE
    WHEN COALESCE(result_image->>'source', '') = 'ark' AND status IN ('SUCCEEDED', 'FAILED') THEN 12
    ELSE 0
  END;

CREATE INDEX generation_job_owner_created_idx
  ON generation_job(owner_id, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS generation_job_owner_created_idx;

ALTER TABLE generation_job
  DROP COLUMN IF EXISTS started_at,
  DROP COLUMN IF EXISTS max_retries,
  DROP COLUMN IF EXISTS failure_category,
  DROP COLUMN IF EXISTS cost_status,
  DROP COLUMN IF EXISTS estimated_cost_fen,
  DROP COLUMN IF EXISTS cancel_requested,
  DROP COLUMN IF EXISTS provider_mode,
  DROP COLUMN IF EXISTS progress,
  DROP COLUMN IF EXISTS stage;

ALTER TABLE generation_job
  DROP CONSTRAINT IF EXISTS generation_job_status_check;

ALTER TABLE generation_job
  ADD CONSTRAINT generation_job_status_check
  CHECK (status IN ('QUEUED', 'RUNNING', 'SUCCEEDED', 'FAILED', 'CANCELLED'));
