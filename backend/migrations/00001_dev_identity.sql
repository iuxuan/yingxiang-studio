-- +goose Up
CREATE TABLE dev_account (
  id uuid PRIMARY KEY,
  username varchar(32) NOT NULL UNIQUE,
  password_hash text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE dev_session (
  token_hash char(64) PRIMARY KEY,
  csrf_token varchar(64) NOT NULL,
  account_id uuid REFERENCES dev_account(id) ON DELETE CASCADE,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX dev_session_expiry_idx ON dev_session(expires_at);

-- +goose Down
DROP TABLE dev_session;
DROP TABLE dev_account;
