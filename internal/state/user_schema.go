package state

import _ "embed"

// userSchemaV1 is the canonical user database schema.
//
//go:embed user_v1.sql
var userSchemaV1 string
