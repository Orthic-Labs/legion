import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const here = (relative) => fileURLToPath(new URL(relative, import.meta.url));
const VERSION = JSON.parse(readFileSync(here("./release/version.json"), "utf8")).version;

const executables = (target) => {
  const file = here(`./dist/native/${target}.executables`);
  if (!existsSync(file)) {
    throw new Error(`${file} is missing; the package job writes the list of executable files beside each release tree`);
  }
  return readFileSync(file, "utf8").split("\n").map((line) => line.trim()).filter(Boolean);
};

const TARGETS = [
  { target: "macos-arm64", label: "macos-aarch64", extension: "tar.gz", program: "bin/legion", policy: "developer-id-notarized" },
  { target: "linux-x86_64", label: "linux-x86_64", extension: "tar.gz", program: "bin/legion", policy: "manifest-sha256-only" },
  { target: "linux-arm64", label: "linux-aarch64", extension: "tar.gz", program: "bin/legion", policy: "manifest-sha256-only" },
  { target: "windows-x86_64", label: "windows-x86_64", extension: "zip", program: "bin/legion.exe", policy: "authenticode-valid" },
];

const assets = TARGETS.map(({ target, label, extension, program, policy }) => {
  const name = `legion-${VERSION}-${label}.${extension}`;
  return {
    target,
    name,
    archive: `dist/archives/${name}`,
    sourceDir: `dist/native/${target}`,
    executablePath: program,
    ...(extension === "zip" ? {} : { executablePaths: executables(target) }),
    nativeSignaturePolicy: policy,
  };
});

export default {
  schema: 1,
  app: "legion",
  version: VERSION,
  directRelease: {
    product: "legion",
    repository: "Orthic-Labs/legion",
    minimumBootstrapVersion: "0.6.106",
    bootstrapVersion: "0.6.106",
    outputDir: "dist/direct-release",
    assets,
    bootstrap: {
      installRootSubdir: "Orthic Labs/Legion",
      posixInstallRootSubdir: "Orthic Labs/Legion",
      executablePath: "bin/legion.exe",
      posixExecutablePath: "bin/legion",
      macosTeamId: "6KLGD3LLKF",
      swapMode: "directory",
      keepPrevious: true,
      activationTimeoutSeconds: 300,
      activationArgs: ["update", "--activate", "--root", "{installRoot}"],
      postSwapArgs: ["update", "--activate", "--root", "{installRoot}", "--confirm"],
      statusArgs: ["update", "--status", "--root", "{installRoot}"],
      healthAssertions: [
        { path: "kind", equals: "legion-update-status" },
        { path: "status", equals: "complete" },
        { path: "release.releaseVersion", equals: "{version}" },
        { path: "programs.legion", equals: "ok" },
        { path: "programs.lg-hook", equals: "ok" },
        { path: "hook", equals: "ok" },
      ],
      generatePosixBootstrap: true,
    },
  },
};
