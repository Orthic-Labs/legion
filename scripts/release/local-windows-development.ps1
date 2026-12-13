param(
    [switch]$BuildOnly,
    [switch]$SkipBuild,
    [switch]$DevelopmentProfile,
    [string]$InnoSetupPath
)

# Launcher only. The work (build, assemble, package, install, verify) is Go:
# internal/xtask/local_windows.go. DevelopmentProfile is accepted so existing
# package.json entries keep working; there is one profile.
$ErrorActionPreference = 'Stop'
$repositoryRoot = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
Push-Location $repositoryRoot
try {
    $arguments = @('local-windows-development', '--repo', $repositoryRoot)
    if ($BuildOnly) { $arguments += '--build-only' }
    if ($SkipBuild) { $arguments += '--skip-build' }
    if ($InnoSetupPath) { $arguments += @('--iscc', $InnoSetupPath) }
    $built = Join-Path $repositoryRoot 'dist/bin/xtask.exe'
    if (Test-Path -LiteralPath $built -PathType Leaf) {
        & $built @arguments
    } else {
        & go run ./cmd/xtask @arguments
    }
    exit $LASTEXITCODE
} finally {
    Pop-Location
}
