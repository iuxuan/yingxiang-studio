package migrations

import _ "embed"

// IdentitySQL is shared with the isolated database integration tests.
//
//go:embed 00001_dev_identity.sql
var IdentitySQL string

//go:embed 00002_comic_projects.sql
var ProjectSQL string

//go:embed 00003_generation_jobs.sql
var JobsSQL string

//go:embed 00004_job_progress_quota.sql
var JobQuotaSQL string
