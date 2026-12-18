package hooks

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
)

// RuntimeStore owns the two state stores used by one dispatch. It is scoped:
// callers must close it when they retain it beyond DispatchWithRuntime.
type RuntimeStore struct {
	Repo        *state.Store
	User        *state.Store
	home        string
	project     string
	diagnostics []error
}

// OpenRuntimeStore validates every supplied location before CreateOrOpen* can
// create anything, then opens repository and user stores on the host platform.
func OpenRuntimeStore(ctx context.Context, sqlite driver.Driver, home, project, commonDir string) (*RuntimeStore, error) {
	p := state.HostPlatform()
	_, err := state.NormalizedAbs(p, home)
	if err != nil {
		return nil, fmt.Errorf("hooks: invalid home: %w", err)
	}
	_, err = state.NormalizedAbs(p, project)
	if err != nil {
		return nil, fmt.Errorf("hooks: invalid project: %w", err)
	}

	if commonDir != "" {
		_, err = state.NormalizedAbs(p, commonDir)
		if err != nil {
			return nil, fmt.Errorf("hooks: invalid common directory: %w", err)
		}
	}
	// Preserve native path spelling for case-sensitive filesystems. Only
	// identity keys may be case-folded.
	stores := &RuntimeStore{home: home, project: filepath.Clean(project)}
	// Repository and user state are independent. A failed optional store must
	// not prevent dispatch, nor leave an unrelated caller database in use.
	var openErr error
	stores.Repo, openErr = state.CreateOrOpenRepo(ctx, sqlite, p, home, project, commonDir)
	if openErr != nil {
		stores.diagnostics = append(stores.diagnostics, redactedStoreDiagnostic("repository", openErr))
	}
	stores.User, openErr = state.CreateOrOpenUser(ctx, sqlite, p, home)
	if openErr != nil {
		stores.diagnostics = append(stores.diagnostics, redactedStoreDiagnostic("user", openErr))
	}
	return stores, nil
}

// redactedStoreDiagnostic keeps per-store failures useful without retaining
// paths, driver messages, or other raw details that could reach persistence.
func redactedStoreDiagnostic(kind string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("hooks: %s store unavailable (%s)", kind, errorTypeName(err))
}

// Close releases both stores. It reports both failures while always attempting
// cleanup of the second store.
func (s *RuntimeStore) Close() error {
	if s == nil {
		return nil
	}
	var repoErr, userErr error
	if s.Repo != nil {
		repoErr = s.Repo.Close()
	}
	if s.User != nil {
		userErr = s.User.Close()
	}
	return errors.Join(repoErr, userErr)
}

// Dependencies binds real runtime stores while preserving caller handlers and
// policy. ProjectRoot is set to the validated absolute project location.
func (s *RuntimeStore) Dependencies(deps DispatchDependencies, project string) (DispatchDependencies, error) {
	if s == nil {
		return DispatchDependencies{}, errors.New("hooks: runtime stores are unavailable")
	}
	deps.DB = nil
	deps.User = s.User
	deps.Repo = s.Repo
	if s.Repo != nil {
		deps.DB = s.Repo.DB
	}
	if s.project != "" {
		project = s.project
	}
	deps.ProjectRoot = project
	if deps.live {
		if len(deps.Config) == 0 {
			deps.Config = LoadHookConfig(s.home, project)
		}
		bindLiveHandlers(&deps, liveManagedMode(s.home, project))
	}
	deps.Failures = &FailureRecorder{
		Log: NewFailureLog(filepath.Join(s.home, ".legion")),
	}
	if s.User != nil {
		deps.Failures.DB = s.User.DB
		deps.Failures.Newer = s.User.Newer
	}
	return deps, nil
}

// DispatchWithRuntime opens the real repository/user stores for one request,
// reports a newer repository schema, dispatches, and closes both stores.
func DispatchWithRuntime(ctx context.Context, req DispatchRequest, deps DispatchDependencies, sqlite driver.Driver, home, project, commonDir string) (response DispatchResponse, dispatchErr error) {
	// Decode before opening stores: malformed host input must not create state.
	env, err := DecodeEnvelope(req.Host, req.Hook, req.Input)
	if err != nil {
		return DispatchResponse{}, err
	}
	if !env.KnownHost || env.Input == InputMalformed || env.Input == InputNotObject {
		return DispatchResponse{}, fmt.Errorf("%w: invalid hook host or input", ErrUsage)
	}
	if ctx != nil && ctx.Err() != nil {
		return DispatchResponse{}, ctx.Err()
	}
	stores, err := OpenRuntimeStore(ctx, sqlite, home, project, commonDir)
	if err != nil {
		return DispatchResponse{}, err
	}
	deps, err = stores.Dependencies(deps, project)
	if err != nil {
		return DispatchResponse{}, errors.Join(err, stores.Close())
	}
	hgTargetOpener = func(ctx context.Context, other string) (*sql.DB, map[string]any, func()) {
		common := ""
		if out := strings.Fields(hgGit(ctx, other, 5*time.Second, "rev-parse", "--path-format=absolute", "--git-common-dir")); len(out) == 1 {
			common = filepath.Clean(filepath.FromSlash(out[0]))
		}
		cfg := LoadHookConfig(home, other)
		s, err := OpenRuntimeStore(ctx, sqlite, home, other, common)
		if err != nil || s == nil || s.Repo == nil {
			if s != nil {
				return nil, cfg, func() { _ = s.Close() }
			}
			return nil, cfg, func() {}
		}
		return s.Repo.DB, cfg, func() { _ = s.Close() }
	}
	defer func() { hgTargetOpener = nil }()
	// Capture only the file sink. The DB is closing, and a newer user schema
	// suppresses normal writes. Never persist raw driver errors or paths.
	log := deps.Failures.Log
	ctx, finish := trackDispatchWithCleanupReporter(ctx, func(error) {
		if log != nil {
			_ = log("hooks: runtime store cleanup failed")
		}
	})
	defer func() { dispatchErr = errors.Join(dispatchErr, finish(stores.Close)) }()
	var schemaDiagnostic error
	if stores.Repo != nil && stores.Repo.Newer {
		env := Envelope{Host: "-", Event: "-", ProjectRoot: deps.ProjectRoot}
		diagnostic := fmt.Errorf("schema-newer: %s", stores.Repo.Path)
		if recordErr := deps.Failures.Record(ctx, env, "", HookResult{Decision: "allow"}, HandlerError{Name: "store", Err: diagnostic}); recordErr != nil {
			schemaDiagnostic = errors.Join(diagnostic, recordErr)
		} else {
			schemaDiagnostic = diagnostic
		}
	}
	// Only the validated runtime root can identify the repository in persisted rows.
	env.ProjectRoot = deps.ProjectRoot
	if deps.SessionPin != nil && stores.Repo != nil && !stores.Repo.Newer && stores.Repo.DB != nil {
		if pin, ok := deps.SessionPin(ctx, stores.Repo.DB, env); ok {
			return DispatchResponse{Envelope: env, Pin: &pin}, nil
		}
	}
	var storeDiagnostic error
	for _, diagnostic := range stores.diagnostics {
		recordErr := deps.Failures.Record(ctx, env, "", HookResult{Decision: "allow"}, HandlerError{Name: "store", Err: diagnostic})
		storeDiagnostic = errors.Join(storeDiagnostic, diagnostic, recordErr)
	}
	response, dispatchErr = Dispatch(ctx, req, deps)
	return response, errors.Join(dispatchErr, schemaDiagnostic, storeDiagnostic)
}
