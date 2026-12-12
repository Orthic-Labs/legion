package state

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const versionQuery = "SELECT version FROM schema_version WHERE id = 1"

const (
	RepoSchemaLatest int64 = 1
	UserSchemaLatest int64 = 1
)

type VersionStatus string

const (
	VersionMissing VersionStatus = "missing"
	VersionInvalid VersionStatus = "invalid"
	VersionFuture  VersionStatus = "future"
	VersionKnown   VersionStatus = "known"
)

type VersionProbe struct {
	Status  VersionStatus
	Version int64
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func ClassifyVersion(version, latest int64) VersionProbe {
	switch {
	case latest < 1 || version < 0:
		return VersionProbe{Status: VersionInvalid, Version: version}
	case version == 0:
		return VersionProbe{Status: VersionMissing}
	case version > latest:
		return VersionProbe{Status: VersionFuture, Version: version}
	}
	return VersionProbe{Status: VersionKnown, Version: version}
}

// ProbeVersion runs the single SELECT core/lib/store.py uses to read the schema
// version. A classification never certifies that the store is valid.
func ProbeVersion(ctx context.Context, q rowQuerier, latest int64) (VersionProbe, error) {
	if q == nil {
		return VersionProbe{Status: VersionInvalid}, errors.New("state: nil version querier")
	}
	var version int64
	err := q.QueryRowContext(ctx, versionQuery).Scan(&version)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ClassifyVersion(0, latest), nil
	case err != nil:
		return VersionProbe{Status: VersionInvalid}, fmt.Errorf("state: read schema version: %w", err)
	}
	return ClassifyVersion(version, latest), nil
}
