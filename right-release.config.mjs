throw new Error(
	"right-release.config.mjs is retired. Legion 1.0.10 releases only through the Go archive path: " +
		"go run ./cmd/xtask build-binaries --release, sign legion only (scripts/ci/sign_macos.sh and the Windows signer), " +
		"go run ./cmd/xtask package-release --signed, go run ./cmd/xtask verify-release. See packaging/README.md. " +
		"The Rust recipe (cargo, engine/Cargo.toml, legion-hook) is not used by any release.",
);
