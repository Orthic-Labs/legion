package productstatus

import "encoding/json"

// Exported seams for the release assembler (internal/xtask). They reuse the
// exact digest and validation code status reads with, so the manifest the
// assembler writes is the manifest status accepts, by construction.

// FileDigest returns the SHA-256 hex digest of one file.
func FileDigest(path string) (string, error) { return fileDigest(path) }

// DirectoryDigest returns the SHA-256 hex digest of a non-symlink directory
// tree, as release.json's declarativeAssetsSha256 binds it.
func DirectoryDigest(root string) (string, error) { return directoryDigest(root) }

// HostRuntimeIdentity returns the platform and architecture names release.json
// uses for the machine running this process.
func HostRuntimeIdentity() (platform, architecture string) { return runtimeIdentity() }

// FrozenRightKitAX returns the RightKit AX identity every manifest must carry.
func FrozenRightKitAX() RightKitAXIdentity {
	return RightKitAXIdentity{Version: rightKitAXVersion, SourceCommit: rightKitAXCommit}
}

// ValidateManifest applies the same checks LoadManifest applies after decoding.
func ValidateManifest(m Manifest) error { return validateManifest(m, "release.json") }

// ValidatePolicyPack applies status' policy-pack validation to raw JSON.
func ValidatePolicyPack(raw json.RawMessage) error { return validatePolicy(raw) }

// VerifyReleaseManifest reads manifestPath strictly and verifies it against the
// release inputs on disk: runtime digest, catalog, MCP schema and assets.
func VerifyReleaseManifest(manifestPath string, in BindingInputs) error {
	m, err := loadManifest(manifestPath)
	if err != nil {
		return err
	}
	return verifyBinding(m, in)
}
