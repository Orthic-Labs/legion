package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/build"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// Scanners that walk directories share a read-only selection of verified inputs.
// Project launchers, package-manager hooks and scanner configuration are never
// implicitly discovered. History and installed licenses have separate selectors.
type scannerInputs struct {
	cargo    cargoScannerData
	outdated bool
	root     string
	once     sync.Once
	dir      string
	err      error
}

func (s *scannerInputs) close() {
	s.cargo.close()
	if s.dir != "" {
		_ = os.RemoveAll(s.dir)
	}
}

func (s *scannerInputs) prepare(ctx context.Context, in toolPlanInput) (string, error) {
	s.once.Do(func() {
		s.dir, s.err = os.MkdirTemp("", "legion-scanners-")
		if s.err == nil {
			s.err = copyScannerInputs(ctx, s.root, s.dir, in)
			if s.err == nil && s.outdated {
				s.err = prepareOutdatedManifests(s.dir, in.Paths)
			}
		}
	})
	return s.dir, s.err
}

// cargo-outdated copies the workspace to its own temporary directory and
// preserves the original permissions there. Make only the disposable manifest
// copies writable. No other scanner or project file shares this directory.
func prepareOutdatedManifests(dir string, paths []string) error {
	stage, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer stage.Close()
	for _, p := range paths {
		name := filepath.Base(p)
		if (name == "Cargo.toml" || name == "Cargo.lock") && !scannerConfig(p) {
			if err := stage.Chmod(filepath.FromSlash(p), 0600); err != nil {
				return err
			}
			if name == "Cargo.toml" {
				if err := bindCargoPaths(stage, filepath.FromSlash(p)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func scannerConfig(p string) bool {
	p = strings.ToLower(filepath.ToSlash(p))
	switch filepath.Base(p) {
	case ".npmrc", ".yarnrc", ".yarnrc.yml",
		"pnpm-workspace.yaml", "pnpm-workspace.yml", ".pnp.cjs", ".pnp.loader.mjs",
		".jscpd.json", ".gitleaks.toml", ".gitleaksignore", ".swiftlint.yml", ".swiftlint.yaml",
		".hadolint.yaml", ".hadolint.yml", "hadolint.yaml", "biome.json", "biome.jsonc",
		"sgconfig.yml", "sgconfig.yaml", "trivy.yaml", "trivy.yml", ".trivyignore", ".trivyignore.yaml",
		"actionlint.yaml", "actionlint.yml", ".semgrepignore", ".opengrepignore", ".knip.json", ".knip.jsonc",
		"knip.json", "knip.jsonc",
		"rust-toolchain", "rust-toolchain.toml":
		return true
	}
	for _, part := range strings.Split(p, "/") {
		if part == ".cargo" || part == ".git" || part == ".audit" || part == "node_modules" {
			return true
		}
	}
	return false
}

func copyScannerInputs(ctx context.Context, root, dir string, in toolPlanInput) error {
	src, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer dst.Close()
	for _, p := range in.Paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := filepath.FromSlash(p)
		if !filepath.IsLocal(name) || filepath.ToSlash(filepath.Clean(name)) != p {
			return errors.New("non-local scanner input")
		}
		// The repository's .gitleaksignore is copied, digest-checked, so gitleaks honors it; other config stays out.
		if scannerConfig(p) && p != gitleaksIgnoreFile {
			continue
		}
		stat, err := src.Lstat(name)
		if err != nil || !stat.Mode().IsRegular() || in.digests[p] == "" {
			return fmt.Errorf("unverified scanner input %q", p)
		}
		raw, err := readInventoryFile(src, p, stat)
		if err != nil || bytesDigest(raw) != in.digests[p] {
			return fmt.Errorf("scanner input changed since freeze: %q", p)
		}
		if err := dst.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			return err
		}
		if err := dst.WriteFile(name, raw, 0o400); err != nil {
			return err
		}
	}
	return nil
}

// A probe is also an invocation. Neither inherits the parent credentials,
// interpreter options, repository executables or tool configuration.
func scannerEnv(home, root string) []string {
	var env, dirs []string
	for _, e := range shellCheckEnv(home) {
		key, _, _ := strings.Cut(e, "=")
		if !strings.EqualFold(key, "PATH") {
			env = append(env, e)
		}
	}
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(p) {
			continue
		}
		real, err := filepath.EvalSymlinks(p)
		if err != nil || root != "" && (!outsideCustodyRun(root, p) || !outsideCustodyRun(root, real)) {
			continue
		}
		dirs = append(dirs, p)
	}
	for _, key := range []string{"GOCACHE", "GOMODCACHE", "GOROOT", "JAVA_HOME", "RUSTUP_HOME"} {
		p := os.Getenv(key)
		if key == "GOMODCACHE" && p == "" {
			// The scanner's HOME is a private folder, so Go would look there for its modules and find none.
			if gopath := filepath.SplitList(build.Default.GOPATH); len(gopath) > 0 {
				p = filepath.Join(gopath[0], "pkg", "mod")
			}
		}
		if filepath.IsAbs(p) && (root == "" || outsideCustodyRun(root, p)) {
			env = append(env, key+"="+p)
		}
	}
	goVersion := "local"
	if strings.HasPrefix(runtime.Version(), "go1.") && !strings.ContainsAny(runtime.Version(), " \t") {
		goVersion = runtime.Version()
	}
	return append(env, "PATH="+strings.Join(dirs, string(os.PathListSeparator)), "TMPDIR="+home,
		"CI=1", "NO_COLOR=1", "LANG=en_US.UTF-8", "PYTHONSAFEPATH=1", "PYTHONNOUSERSITE=1",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+nullDevice(), "GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_COUNT=3", "GIT_CONFIG_KEY_0=core.fsmonitor", "GIT_CONFIG_VALUE_0=false",
		"GIT_CONFIG_KEY_1=core.hooksPath", "GIT_CONFIG_VALUE_1="+nullDevice(),
		"GIT_CONFIG_KEY_2=credential.helper", "GIT_CONFIG_VALUE_2=",
		"GOTOOLCHAIN="+goVersion, "GOPROXY=off", "GOFLAGS=-mod=readonly", "GOWORK=off", "CGO_ENABLED=0",
		"CARGO_NET_OFFLINE=true", "NPM_CONFIG_IGNORE_SCRIPTS=true", "NPM_CONFIG_UPDATE_NOTIFIER=false",
		"NPM_CONFIG_FUND=false", "NPM_CONFIG_IGNORE_PNPMFILE=true", "npm_config_manage_package_manager_versions=false",
		"PNPM_CONFIG_MANAGE_PACKAGE_MANAGER_VERSIONS=false", "PNPM_CONFIG_IGNORE_PNPMFILE=true",
		"COREPACK_ENABLE_PROJECT_SPEC=0", "COREPACK_ENABLE_NETWORK=0", "SEMGREP_SEND_METRICS=off", "SEMGREP_ENABLE_VERSION_CHECK=0")
}

// besideTool puts the tool's own folder first on PATH: some launchers find their engine by name, and would otherwise
// start another copy's.
func besideTool(env []string, bin string) []string {
	if !filepath.IsAbs(bin) {
		return env
	}
	for i, e := range env {
		if rest, ok := strings.CutPrefix(e, "PATH="); ok {
			env[i] = "PATH=" + filepath.Dir(bin)
			if rest != "" { // an empty entry would mean the current folder, which is the audited one
				env[i] += string(os.PathListSeparator) + rest
			}
		}
	}
	return env
}

// A package-manager command sees only the manifest facts and the pinned graph.
// In particular the packageManager field cannot choose another executable.
func packageScannerDir(root, dir, dst string) error {
	src, err := os.OpenRoot(filepath.Join(root, filepath.FromSlash(dir)))
	if err != nil {
		return err
	}
	defer src.Close()
	for _, name := range []string{"package.json", "package-lock.json", "pnpm-lock.yaml"} {
		raw, err := src.ReadFile(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if name == "package.json" {
			var fields map[string]json.RawMessage
			if err = json.Unmarshal(raw, &fields); err != nil {
				return err
			}
			for key := range fields {
				switch key {
				case "name", "version", "private", "dependencies", "devDependencies", "peerDependencies", "optionalDependencies", "overrides", "engines":
				default:
					delete(fields, key)
				}
			}
			if raw, err = json.Marshal(fields); err != nil {
				return err
			}
		}
		if err = os.WriteFile(filepath.Join(dst, name), raw, 0o400); err != nil {
			return err
		}
	}
	return nil
}

// The 6.56.2 plugin table calls config loaders and registered compilers even
// when no knip config is present. Explicit false disables both discovery paths.
// Qualify the table again before accepting a different Knip release.
const scannerKnipVersion = "6.56.2"
const scannerKnipPlugins = `
angular astro astro-db astro-markdoc astro-og-canvas ava aws-cdk babel biome borp buf bumpp bun c8
capacitor catalyst changelogen changelogithub changesets commitizen commitlint convex
create-typescript-app cspell cucumber cypress danger dependency-cruiser docusaurus dotenv drizzle
electron-builder electron-forge electron-vite eleventy ember ember-template-lint env env-cmd esbuild
eslint evalite eve execa expo expo-router expressive-code fast filesystem-routing firebase flue
fumadocs gatsby git-hooks github-action github-actions glob graphql-codegen hardhat husky
i18next-parser jasmine jest karma knex kysely-codegen ladle laravel-vite-plugin lefthook lingui
lint-staged linthtml lit lockfile-lint lost-pixel lunaria maestro markdownlint marko mastra mcp mdx
mdxlint metro mikro-orm mise mocha moonrepo msw nano-spawn nano-staged nest netlify next next-intl
next-mdx nitro node node-modules-inspector nodemon npm-package-json-lint nuxt nuxtjs-i18n nx nyc
oclif openapi-ts openclaw orval osls oxc-node oxfmt oxlint panda-css parcel payload pino playwright
playwright-ct playwright-test plop pm2 pnpm postcss pre-commit preconstruct prettier prisma purgecss
quasar qwik railway raycast react-cosmos react-email react-native react-router relay release-it
remark remix remotion retry-cli rolldown rollup rsbuild rslib rslint rspack rspress rstest sanity
semantic-release sentry serverless-framework simple-git-hooks size-limit solidjs-vite-plugin sst
starlight start-server-and-test stencil storybook stryker stylelint supabase svelte sveltejs-package
sveltekit svgo svgr swc syncpack tailwind tanstack-router taskfile tauri temporal textlint travis
trigger-dev ts-node ts-node-dev tsd tsdown tsrs tsup tsx turbo typedoc typescript
typescript-content-mapper unbuild unocss unplugin-auto-import unplugin-icons unplugin-vue-components
unplugin-vue-i18n unplugin-vue-markdown unplugin-vue-router varlock vercel vercel-og vike vite
vite-node vite-plugin-pages vite-plugin-pwa vite-plugin-vue-layouts-next vite-plus
vite-pwa-assets-generator vitepress vitest vue web-test-runner webdriver-io webpack wireit wrangler
wxt xo yarn yorkie zx
`

func scannerKnipConfig() string {
	flags := map[string]bool{}
	for _, name := range strings.Fields(scannerKnipPlugins) {
		flags[name] = false
	}
	raw, _ := json.Marshal(flags)
	return string(raw)
}
