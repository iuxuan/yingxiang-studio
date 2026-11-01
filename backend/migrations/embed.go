package migrations

import _ "embed"

// IdentitySQL is shared with the isolated database integration tests.
//
//go:embed 00001_dev_identity.sql
var IdentitySQL string
