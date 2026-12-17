import { readFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const releaseVersion = JSON.parse(
	readFileSync(fileURLToPath(new URL("./release/version.json", import.meta.url)), "utf8"),
).version;

/**
 * Windows release identity is intentionally explicit. The package script
 * accepts only these two entries and binds every archive to its Cargo target
 * triple, native architecture, and executable name.
 */
export const WINDOWS_ARCHITECTURES = Object.freeze({
	x86_64: Object.freeze({
		platform: "windows",
		architecture: "x86_64",
		nativeArchitecture: "x64",
		targetTriple: "x86_64-pc-windows-msvc",
		artifactId: "windows-x86_64",
		assemblyRoot: `dist/native/windows-x86_64/legion-${releaseVersion}`,
		archive: `legion-${releaseVersion}-windows-x86_64.zip`,
	}),
	arm64: Object.freeze({
		platform: "windows",
		architecture: "arm64",
		nativeArchitecture: "arm64",
		targetTriple: "aarch64-pc-windows-msvc",
		artifactId: "windows-arm64",
		assemblyRoot: `dist/native/windows-arm64/legion-${releaseVersion}`,
		archive: `legion-${releaseVersion}-windows-arm64.zip`,
	}),
});

export const MACOS_ARCHITECTURES = Object.freeze({
	arm64: Object.freeze({
		platform: "macos",
		architecture: "arm64",
		targetTriple: "aarch64-apple-darwin",
	}),
	x86_64: Object.freeze({
		platform: "macos",
		architecture: "x86_64",
		targetTriple: "x86_64-apple-darwin",
	}),
});

/**
 * Installed-product boundary shared by packaging, bootstrap, and native
 * qualification.  Only `current` is a production binding; version roots are
 * immutable bootstrap state and never appear in client/PATH registrations.
 */
export const WINDOWS_INSTALL_CONTRACT = Object.freeze({
	origin: "installed",
	localAppDataSubdir: Object.freeze(["Orthic Labs", "Legion"]),
	installRootSubdir: "Orthic Labs/Legion",
	stableCurrentName: "current",
	previousCurrentName: "current.previous",
	nextCurrentName: ".current-next",
	integrationJournalName: "integration-journal.json",
	executablePath: "bin/legion.exe",
	generationFormat: "release-version:declarative-assets-sha256",
	forbiddenBindingSegments: Object.freeze(["repo", "dist", "target", "node_modules"]),
});

const windowsX64 = WINDOWS_ARCHITECTURES.x86_64;
const windowsArm64 = WINDOWS_ARCHITECTURES.arm64;
const selectedArchitecture = String(process.env.LEGION_WINDOWS_ARCH ?? process.env.RIGHT_GIT_RELEASE_ARCHITECTURE ?? "x86_64").trim().toLowerCase();
if (!WINDOWS_ARCHITECTURES[selectedArchitecture]) {
	throw new Error(`unsupported LEGION_WINDOWS_ARCH: ${selectedArchitecture}; expected x86_64 or arm64`);
}
const selectedWindows = WINDOWS_ARCHITECTURES[selectedArchitecture];
const selectedOutput = `dist/releases/windows/${releaseVersion}/${selectedWindows.architecture}`;
const selectedReceipt = `.right-release/receipts/windows-${selectedWindows.architecture}-raw-exe.json`;
const selectedProvenance = `.right-release/receipts/windows-${selectedWindows.architecture}-provenance.json`;
const selectedQualification = `.right-release/receipts/windows-${selectedWindows.architecture}-qualification.json`;
const selectedCandidateReceipt = `.right-release/receipts/windows-${selectedWindows.architecture}-candidate-input.json`;
const selectedCandidate = process.env.LEGION_UNSIGNED_CANDIDATE_ROOT ?? "REQUIRED_LEGION_UNSIGNED_CANDIDATE_ROOT";
const selectedSourceRevision = process.env.LEGION_SOURCE_REVISION ?? "REQUIRED_LEGION_SOURCE_REVISION";
// RightKit owns target namespaces for outer xtask & release hooks.
const XTASK = Object.freeze(["run", "-q", "--locked", "--release", "--manifest-path", "engine/Cargo.toml", "-p", "xtask", "--"]);
const selectedCandidatePrePackage = Object.freeze({
	cmd: "cargo",
	args: Object.freeze([
		...XTASK,
		"prepare-windows-candidate-finalization",
		"--candidate",
		selectedCandidate,
		"--architecture",
		selectedWindows.architecture,
		"--source-revision",
		selectedSourceRevision,
		"--version",
		releaseVersion,
		"--output",
		selectedWindows.assemblyRoot,
		"--receipt",
		selectedCandidateReceipt,
	]),
});

const macArchitecture = String(process.env.LEGION_MACOS_ARCH ?? process.env.RIGHT_GIT_RELEASE_ARCHITECTURE ?? "arm64").trim().toLowerCase();
if (!MACOS_ARCHITECTURES[macArchitecture]) {
	throw new Error(`unsupported LEGION_MACOS_ARCH: ${macArchitecture}; expected arm64 or x86_64`);
}
const selectedMac = MACOS_ARCHITECTURES[macArchitecture];
const macAssemblyRoot = `dist/native/macos-${macArchitecture}/legion-${releaseVersion}`;
const macDevelopmentRoot = `dist/development/macos-${macArchitecture}/legion-${releaseVersion}`;
const macOutput = `dist/releases/mac/${releaseVersion}/${macArchitecture}`;
const macStem = `legion-${releaseVersion}-macos-${macArchitecture}`;
const macArchive = `${macOutput}/${macStem}.tar.gz`;
const macSbom = `${macOutput}/${macStem}.cdx.json`;
const macProvenance = `${macOutput}/${macStem}.intoto.jsonl`;
const macNotarizationArchive = `.right-release/notary/${macStem}.zip`;
const macCandidateReceipt = `.right-release/receipts/macos-${macArchitecture}-candidate-input.json`;
const macSigningReceipt = `.right-release/receipts/macos-${macArchitecture}-signing.json`;
const macNotarizationReceipt = `.right-release/receipts/macos-${macArchitecture}-notarization.json`;
const macCandidatePrePackage = Object.freeze({
	cmd: "cargo",
	args: Object.freeze([
		...XTASK,
		"finalize-macos-candidate",
		"--candidate",
		selectedCandidate,
		"--architecture",
		macArchitecture,
		"--source-revision",
		selectedSourceRevision,
		"--version",
		releaseVersion,
		"--output",
		macAssemblyRoot,
		"--receipt",
		macCandidateReceipt,
	]),
});

export default {
	schema: 1,
	app: "legion",
	hostedWorkflows: "right-git-ci-only",
	version: releaseVersion,
	distribution: {
		provider: "github-releases",
		repository: "Orthic-Labs/legion",
		payloadAuthority: "immutable-github-release",
		manifestAuthority: "release-manifest.json+release-manifest.cat",
		manifest: {
			file: "release-manifest.json",
			signature: "release-manifest.cat",
			signatureAlgorithm: "authenticode-catalog-sha256",
			signatureProvider: "windows-authenticode-catalog",
			signatureProviderVersion: 1,
		},
		checksums: {
			file: "checksums.json",
			role: "manifest-bound-convenience",
		},
		publisher: "rightkit-release",
		bootstrap: {
			provider: "rightkit-worker-r2",
			publisher: "rightkit-release",
			mode: "worker-r2-stable-object",
			payloadAuthority: "immutable-github-release",
			stableUrl: "https://legion.orthiclabs.com/install.ps1",
			objectKey: "legion/install.ps1",
		},
		install: WINDOWS_INSTALL_CONTRACT,
	},
	packageManager: "pnpm",
	workdir: ".",
	checks: ["legion:check"],
	releaseVerifier: "engine/xtask/src/verify_release.rs",
	buildInputs: {
		include: [
			"engine/**",
			"skills/**",
			"packs/native/manifest.v1.json",
			"src/registry/**",
			"release/**",
			"packaging/windows/sign.md",
			"packaging/macos/sign.md",
			"docs/THIRD_PARTY_NOTICES.md",
			"package.json",
			"pnpm-lock.yaml",
		],
	},
	development: {
		targets: {
			// Release profile only: the broker refuses any other (RK_PROFILE_REFUSED; Adrian,
			// 2026-11-03, rustright BROKER-CONTRACT interface item 17: "i want all dev completely
			// gone. all debug too ... single build dir per app").
			mac: {
				build: [
					{
						name: "unsigned native Legion binaries",
						cmd: "rustright",
						args: ["cargo", "build", "--locked", "--manifest-path", "engine/Cargo.toml", "--profile", "release", "--target", selectedMac.targetTriple, "-p", "legion", "-p", "legion-hook", "-p", "xtask", "--message-format=json-render-diagnostics"],
					},
					{
						name: "assemble unsigned development payload",
						cmd: "rustright",
						args: ["cargo", "run", "--locked", "--manifest-path", "engine/Cargo.toml", "--profile", "release", "--target", selectedMac.targetTriple, "-p", "xtask", "--", "assemble-native-release", "--profile", "release", "--platform", "macos", "--architecture", macArchitecture, "--target", selectedMac.targetTriple, "--out", macDevelopmentRoot, "--force"],
					},
				],
				install: {
					kind: "portable",
					sourceDirectory: macDevelopmentRoot,
					installRoot: join(homedir(), "Library", "Application Support", "Orthic Labs", "Legion"),
					entrypoint: "bin/legion",
					activation: { kind: "current" },
				},
			},
		},
	},
	nativeAssembly: {
		cargoManifest: "engine/Cargo.toml",
		defaultProfile: "release",
		localProvenanceScheme: "local-build",
		signedProvenanceScheme: "rightkit-release",
		targetArchitectures: WINDOWS_ARCHITECTURES,
		candidateInput: "exact-unsigned-candidate",
		archive: `${selectedOutput}/${selectedWindows.archive}`,
		packageHook: selectedCandidatePrePackage,
		finalizer: {
			cmd: "pnpm",
			args: [
				"native:assemble",
				"--",
				"--profile",
				"release",
				"--platform",
				"windows",
				"--architecture",
				selectedWindows.architecture,
				"--target",
				selectedWindows.targetTriple,
				"--out",
				selectedWindows.assemblyRoot,
				"--finalize-signed",
				"--provenance",
				"{provenance}",
			],
			output: selectedProvenance,
		},
		packageIdentity: {
			name: selectedWindows.archive,
			path: `${selectedOutput}/${selectedWindows.archive}`,
			kind: "portable-zip",
			version: releaseVersion,
			target: selectedWindows.targetTriple,
			platform: "windows",
			architecture: selectedWindows.architecture,
		},
	},
	// Legion's Cargo workspace is engine/, not the repository root or src-tauri/.
	releaseSwitches: { manifest: "engine/Cargo.toml" },
	targets: {
		win: {
			// Portable RightKit signing remains fail-closed until every raw EXE has
			// matching Authenticode plus installed-product qualification evidence.
			signed: true,
			platform: "windows",
			targetTriple: selectedWindows.targetTriple,
			packageKind: "portable-zip",
			distribution: "direct-bootstrap",
			defaultArchitecture: "x86_64",
			selectedArchitecture,
			architectures: WINDOWS_ARCHITECTURES,
			releaseArchitectures: ["x86_64", "arm64"],
			signingContract: "windows-raw-exe-authenticode-before-portable-v1",
			manifestSigningContract: "windows-authenticode-catalog-v1",
			publishBlocked: "direct bootstrap remains blocked until signed manifest catalog, native signatures, provenance, qualification, and channel evidence are verified",
			prePackage: selectedCandidatePrePackage,
			sign: {
				// These are evidence seams, not permission to bypass signing. The
				// release remains blocked while these paths lack a Valid receipt.
				prePackageFiles: [
					`${selectedWindows.assemblyRoot}/bin/legion.exe`,
					`${selectedWindows.assemblyRoot}/bin/legion-hook.exe`,
				],
				receipt: selectedReceipt,
				requiredEnvironment: [
					"AZURE_ARTIFACT_SIGNING_DLIB_PATH",
					"AZURE_ARTIFACT_SIGNING_ENDPOINT",
					"AZURE_ARTIFACT_SIGNING_ACCOUNT",
					"AZURE_ARTIFACT_SIGNING_PROFILE",
				],
			},
			evidence: {
				candidateInput: selectedCandidateReceipt,
				signature: selectedReceipt,
				provenance: selectedProvenance,
				qualification: selectedQualification,
				artifacts: ["release-manifest.json", "release-manifest.cat", "checksums.json", "*.cdx.json", "*.intoto.jsonl", "install.ps1"],
			},
			package: {
				cmd: "pnpm",
				args: [
					"windows:package",
					"--",
					"--architecture",
					selectedWindows.architecture,
					"--input",
					selectedWindows.assemblyRoot,
					"--source-revision",
					selectedSourceRevision,
					"--output",
					selectedOutput,
					"--force",
				],
			},
			packageMatrix: [
				{
					platform: windowsX64.platform,
					architecture: windowsX64.architecture,
					nativeArchitecture: windowsX64.nativeArchitecture,
					targetTriple: windowsX64.targetTriple,
					input: selectedCandidate,
					output: `dist/releases/windows/${releaseVersion}/x86_64`,
					archive: windowsX64.archive,
					receipt: `.right-release/receipts/windows-${windowsX64.architecture}-raw-exe.json`,
					candidateReceipt: `.right-release/receipts/windows-${windowsX64.architecture}-candidate-input.json`,
					provenance: `.right-release/receipts/windows-${windowsX64.architecture}-provenance.json`,
					qualification: `.right-release/receipts/windows-${windowsX64.architecture}-qualification.json`,
					artifact: `dist/releases/windows/${releaseVersion}/x86_64/${windowsX64.archive}`,
				},
				{
					platform: windowsArm64.platform,
					architecture: windowsArm64.architecture,
					nativeArchitecture: windowsArm64.nativeArchitecture,
					targetTriple: windowsArm64.targetTriple,
					input: selectedCandidate,
					output: `dist/releases/windows/${releaseVersion}/arm64`,
					archive: windowsArm64.archive,
					receipt: `.right-release/receipts/windows-${windowsArm64.architecture}-raw-exe.json`,
					candidateReceipt: `.right-release/receipts/windows-${windowsArm64.architecture}-candidate-input.json`,
					provenance: `.right-release/receipts/windows-${windowsArm64.architecture}-provenance.json`,
					qualification: `.right-release/receipts/windows-${windowsArm64.architecture}-qualification.json`,
					artifact: `dist/releases/windows/${releaseVersion}/arm64/${windowsArm64.archive}`,
				},
			],
			artifacts: [
				`${selectedOutput}/${selectedWindows.archive}`,
			],
		},
		mac: {
			signed: true,
			platform: "macos",
			architecture: macArchitecture,
			targetTriple: selectedMac.targetTriple,
			architectures: MACOS_ARCHITECTURES,
			packageKind: "portable-tar-gz",
			distribution: "direct-bootstrap",
			signingContract: "macos-developer-id-notarized-portable-v1",
			publishBlocked: "release publication remains separate from signed candidate production",
			prePackage: macCandidatePrePackage,
			sign: {
				prePackageFiles: [
					`${macAssemblyRoot}/bin/legion`,
					`${macAssemblyRoot}/bin/legion-hook`,
				],
				receipt: macSigningReceipt,
			},
			notarize: {
				file: macNotarizationArchive,
				receipt: macNotarizationReceipt,
				// Bare command-line binaries cannot carry a stapled ticket.
				staple: false,
			},
			package: {
				cmd: "cargo",
				args: [
					...XTASK,
					"finalize-macos-candidate",
					"--package",
					"--input",
					macAssemblyRoot,
					"--output",
					macOutput,
					"--notarization-archive",
					macNotarizationArchive,
					"--architecture",
					macArchitecture,
					"--source-revision",
					selectedSourceRevision,
					"--version",
					releaseVersion,
				],
			},
			evidence: {
				candidateInput: macCandidateReceipt,
				signature: macSigningReceipt,
				notarization: macNotarizationReceipt,
				provenance: macProvenance,
				sbom: macSbom,
			},
			artifacts: [macArchive, macSbom, macProvenance],
		},
	},
	directRelease: {
		product: "legion",
		repository: "Orthic-Labs/legion",
		minimumBootstrapVersion: "1.0.5",
		bootstrapVersion: releaseVersion,
		outputDir: "dist/direct-release",
		assets: [
			{
				target: "macos-arm64",
				name: `legion-${releaseVersion}-macos-arm64.tar.gz`,
				archive: `dist/archives/legion-${releaseVersion}-macos-arm64.tar.gz`,
				sourceDir: `dist/native/macos-arm64/legion-${releaseVersion}`,
				executablePath: "bin/legion",
				nativeSignaturePolicy: "developer-id-notarized",
			},
			{
				target: "linux-x86_64",
				name: `legion-${releaseVersion}-linux-x86_64.tar.gz`,
				archive: `dist/archives/legion-${releaseVersion}-linux-x86_64.tar.gz`,
				sourceDir: `dist/native/linux-x86_64/legion-${releaseVersion}`,
				executablePath: "bin/legion",
				nativeSignaturePolicy: "manifest-sha256-only",
			},
			{
				target: "linux-arm64",
				name: `legion-${releaseVersion}-linux-arm64.tar.gz`,
				archive: `dist/archives/legion-${releaseVersion}-linux-arm64.tar.gz`,
				sourceDir: `dist/native/linux-arm64/legion-${releaseVersion}`,
				executablePath: "bin/legion",
				nativeSignaturePolicy: "manifest-sha256-only",
			},
			{
				target: "windows-x86_64",
				name: `legion-${releaseVersion}-windows-x86_64.zip`,
				archive: `dist/archives/legion-${releaseVersion}-windows-x86_64.zip`,
				sourceDir: WINDOWS_ARCHITECTURES.x86_64.assemblyRoot,
				executablePath: WINDOWS_INSTALL_CONTRACT.executablePath,
				nativeSignaturePolicy: "authenticode-valid",
			},
		],
		bootstrap: {
			installRootSubdir: WINDOWS_INSTALL_CONTRACT.installRootSubdir,
			posixInstallRootSubdir: "orthic-legion",
			executablePath: WINDOWS_INSTALL_CONTRACT.executablePath,
			posixExecutablePath: "bin/legion",
			macosTeamId: "6KLGD3LLKF",
			acceptedPosixManifestSigners: [
				{
					id: "orthic-posix-ecdsa-v1",
					publicKeyPem: "-----BEGIN PUBLIC KEY-----\nMFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEP76iPsuy+mxxZQ/D2/XOaJEqYK1H\n+X5rLDmnNphgWRUpBWc68p3lMyDc0YWRc6ueNMKxPro+vhSAG1BeRTQysA==\n-----END PUBLIC KEY-----\n",
				},
			],
			activationArgs: ["setup", "install", "--confirm"],
			postSwapArgs: ["setup", "install", "--confirm"],
			statusArgs: ["setup", "status", "--json"],
			healthAssertions: [
				{ path: "kind", equals: "legion-setup-status" },
				{ path: "schemaVersion", equals: 1 },
			],
			generatePosixBootstrap: true,
		},
	},
};
