-- +goose Up
CREATE TABLE generation_job (
  id uuid PRIMARY KEY,
  owner_id uuid NOT NULL REFERENCES dev_account(id) ON DELETE CASCADE,
  project_id uuid NOT NULL REFERENCES comic_project(id) ON DELETE CASCADE,
  panel_id uuid NOT NULL,
  kind varchar(32) NOT NULL CHECK (kind IN ('PANEL_RENDER')),
  status varchar(32) NOT NULL CHECK (status IN ('QUEUED', 'RUNNING', 'SUCCEEDED', 'FAILED', 'CANCELLED')),
  idempotency_key varchar(128) NOT NULL,
  request_hash char(64) NOT NULL,
  input_snapshot jsonb NOT NULL,
  result_image jsonb,
  error_message text NOT NULL DEFAULT '',
  attempts smallint NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  finished_at timestamptz,
  UNIQUE (owner_id, idempotency_key)
);

CREATE INDEX generation_job_owner_project_idx
  ON generation_job(owner_id, project_id, created_at DESC, id DESC);

CREATE INDEX generation_job_owner_panel_idx
  ON generation_job(owner_id, project_id, panel_id, created_at DESC, id DESC);

CREATE INDEX generation_job_status_updated_idx
  ON generation_job(status, updated_at ASC);

-- +goose Down
DROP TABLE generation_job;
