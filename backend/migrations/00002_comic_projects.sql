-- +goose Up
CREATE TABLE comic_project (
  id uuid PRIMARY KEY,
  owner_id uuid NOT NULL REFERENCES dev_account(id) ON DELETE CASCADE,
  title varchar(80) NOT NULL,
  version bigint NOT NULL CHECK (version BETWEEN 1 AND 9007199254740991),
  settings jsonb NOT NULL,
  create_hash char(64) NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX comic_project_owner_updated_idx ON comic_project(owner_id, updated_at DESC, id DESC);
CREATE TABLE comic_character (
  project_id uuid NOT NULL REFERENCES comic_project(id) ON DELETE CASCADE,
  id uuid NOT NULL,
  position smallint NOT NULL CHECK (position BETWEEN 0 AND 1),
  content jsonb NOT NULL,
  PRIMARY KEY(project_id, id),
  UNIQUE(project_id, position)
);
CREATE TABLE comic_panel (
  project_id uuid NOT NULL REFERENCES comic_project(id) ON DELETE CASCADE,
  id uuid NOT NULL,
  position smallint NOT NULL CHECK (position BETWEEN 0 AND 7),
  content jsonb NOT NULL,
  PRIMARY KEY(project_id, id),
  UNIQUE(project_id, position)
);

-- +goose Down
DROP TABLE comic_panel;
DROP TABLE comic_character;
DROP TABLE comic_project;
