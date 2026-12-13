package state

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// PrepareFunc migrates a caller-owned database. newer reports that the store
// was written by a later Legion version and must be treated as read-only.
type PrepareFunc func(context.Context, *sql.DB) (newer bool, err error)

// Store owns the database opened for one state path. Close must be called by
// the owner when its scoped use ends.
type Store struct {
	DB    *sql.DB
	Path  string
	Kind  string
	Newer bool
}

func (s *Store) Close() error {
	if s == nil || s.DB == nil {
		return nil
	}
	return s.DB.Close()
}

// OpenExisting opens an already-present state file. The existence check is
// deliberately before sql.OpenDB: drivers commonly create a missing file.
func OpenExisting(ctx context.Context, sqlite driver.Driver, path, kind string, prepare PrepareFunc) (*Store, error) {
	if sqlite == nil {
		return nil, errors.New("state: nil SQLite driver")
	}
	if prepare == nil {
		return nil, errors.New("state: nil state preparer")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := CheckManagedDirectory(filepath.Dir(path)); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("state: stat %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("state: %q is not a regular file", path)
	}

	dsn, err := existingDSN(path)
	if err != nil {
		return nil, err
	}
	readOnly := &atomic.Bool{}
	wal := &atomic.Bool{}
	db := sql.OpenDB(&pragmaConnector{sqlite: sqlite, dsn: dsn, readOnly: readOnly, wal: wal})
	// Limit bootstrap to one connection. No idle connection can bypass a
	// later query_only decision on a database from a newer release.
	db.SetMaxOpenConns(1)
	closeOnError := true
	defer func() {
		if closeOnError {
			_ = db.Close()
		}
	}()
	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("state: open %q: %w", path, err)
	}
	// Inspect the header before selecting a persistent journal mode. A newer
	// store must not be modified even by connection setup.
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	version, err := repoSchemaVersionOf(ctx, conn)
	if closeErr := conn.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, fmt.Errorf("state: inspect %q: %w", path, err)
	}
	newer := version > repoSchemaVersion
	if !newer {
		newer, err = prepare(ctx, db)
	}
	if err != nil {
		return nil, fmt.Errorf("state: prepare %q: %w", path, err)
	}
	// A migration can still reject an apparently current schema. Leave the
	// persistent journal mode untouched until preparation has succeeded.
	if !newer {
		var journal string
		if err := db.QueryRowContext(ctx, "PRAGMA journal_mode=WAL").Scan(&journal); err != nil {
			return nil, fmt.Errorf("state: enable WAL: %w", err)
		}
		if !strings.EqualFold(journal, "wal") {
			return nil, fmt.Errorf("state: SQLite refused WAL mode")
		}
		wal.Store(true)
	}
	if newer {
		readOnly.Store(true)
		// Apply query_only to the connection that is currently checked out;
		// future connections receive it from pragmaConnector as well.
		conn, connErr := db.Conn(ctx)
		if connErr != nil {
			return nil, fmt.Errorf("state: configure newer store %q: %w", path, connErr)
		}
		_, execErr := conn.ExecContext(ctx, "PRAGMA query_only=ON")
		closeErr := conn.Close()
		if execErr != nil {
			return nil, fmt.Errorf("state: configure newer store %q: %w", path, execErr)
		}
		if closeErr != nil {
			return nil, fmt.Errorf("state: release newer store connection %q: %w", path, closeErr)
		}
	}
	closeOnError = false
	return &Store{DB: db, Path: path, Kind: kind, Newer: newer}, nil
}

func OpenExistingRepo(ctx context.Context, sqlite driver.Driver, p Platform, home, project, commonDir string) (*Store, error) {
	path, err := RepoDBPath(p, home, project, commonDir)
	if err != nil {
		return nil, err
	}
	return OpenExisting(ctx, sqlite, path, "repo", PrepareRepoSchema)
}

func OpenExistingUser(ctx context.Context, sqlite driver.Driver, p Platform, home string) (*Store, error) {
	path, err := UserDBPath(p, home)
	if err != nil {
		return nil, err
	}
	return OpenExisting(ctx, sqlite, path, "user", PrepareUserSchema)
}

// SQLite mode=rw forbids creation even if the file disappears after Stat.
func existingDSN(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	slash := filepath.ToSlash(absolute)
	if strings.HasPrefix(slash, "//") {
		slash = "//" + slash
	} else if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	u := url.URL{Scheme: "file", Path: slash, RawQuery: "mode=rw"}
	return u.String(), nil
}

type pragmaConnector struct {
	sqlite   driver.Driver
	dsn      string
	readOnly *atomic.Bool
	wal      *atomic.Bool
}

func (c *pragmaConnector) Driver() driver.Driver { return c.sqlite }

func (c *pragmaConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := c.sqlite.Open(c.dsn)
	if err != nil {
		return nil, err
	}
	if err := configureConnection(ctx, conn, c.readOnly.Load(), c.wal.Load()); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

func connectionPragmas(readOnly, wal bool) []string {
	statements := []string{
		"PRAGMA busy_timeout=5000",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA foreign_keys=ON",
	}
	if wal && !readOnly {
		statements = append(statements, "PRAGMA journal_mode=WAL")
	}
	if readOnly {
		statements = append(statements, "PRAGMA query_only=ON")
	}
	return statements
}

func configureConnection(ctx context.Context, conn driver.Conn, readOnly, wal bool) error {
	for _, statement := range connectionPragmas(readOnly, wal) {
		if err := execDriver(ctx, conn, statement); err != nil {
			return fmt.Errorf("state: %s: %w", statement, err)
		}
	}
	return nil
}

func execDriver(ctx context.Context, conn driver.Conn, query string) error {
	if execer, ok := conn.(driver.ExecerContext); ok {
		_, err := execer.ExecContext(ctx, query, nil)
		if !errors.Is(err, driver.ErrSkip) {
			return err
		}
	}
	if execer, ok := conn.(driver.Execer); ok {
		_, err := execer.Exec(query, nil)
		if !errors.Is(err, driver.ErrSkip) {
			return err
		}
	}
	stmt, err := conn.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()
	_, err = stmt.Exec(nil)
	return err
}
