[CmdletBinding()]
param(
    [string]$Archive = "",
    [string]$Sha256 = "",
    [string]$FromSource = "",
    [string]$Root = "",
    [switch]$NoHosts,
    [switch]$NonInteractive,
    [switch]$Help
)

$ErrorActionPreference = "Stop"

$usage = @"
usage: install.ps1 -Archive FILE [-Sha256 HEX] [options]
       install.ps1 -FromSource DIR [options]

  -Archive FILE      a Legion release archive (.zip) for Windows.
                     Its SHA-256 is read from FILE.sha256 unless -Sha256 gives it.
  -FromSource DIR    build the release from a checkout of the repository (needs go).
  -Root DIR          install root (default: %LOCALAPPDATA%\Orthic Labs\Legion).
  -NoHosts           install the files and register no harness.
  -NonInteractive    do not ask before installing.

Installs under your user profile, without administrator rights. The previous
release is kept and is restored if the new one cannot be activated. A harness
asks you to trust the hooks the next time it starts; this script does not
answer for you.
"@

function Fail([string]$Message, [int]$Code = 1) {
    [Console]::Error.WriteLine("install.ps1: $Message")
    exit $Code
}

if ($Help) {
    Write-Output $usage
    exit 0
}
if ($Archive -and $FromSource) {
    Fail "pass -Archive or -FromSource, not both" 2
}
if (-not $Archive -and -not $FromSource) {
    [Console]::Error.WriteLine($usage)
    Fail "no public Legion release is published yet, so there is nothing to download. Pass -Archive or -FromSource." 2
}

$work = Join-Path ([System.IO.Path]::GetTempPath()) ("legion-install." + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $work | Out-Null
$code = 0
try {
    if ($Archive) {
        if (-not (Test-Path -LiteralPath $Archive -PathType Leaf)) {
            Fail "$Archive is not a file"
        }
        if (-not $Sha256) {
            $sumFile = "$Archive.sha256"
            if (-not (Test-Path -LiteralPath $sumFile -PathType Leaf)) {
                Fail "no checksum: pass -Sha256 or put $sumFile beside the archive"
            }
            $Sha256 = ((Get-Content -LiteralPath $sumFile -TotalCount 1) -split "\s+")[0]
        }
        $got = (Get-FileHash -LiteralPath $Archive -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($got -ne $Sha256.ToLowerInvariant()) {
            Fail "checksum mismatch for ${Archive}: expected $Sha256, got $got. Nothing was installed."
        }
        $unpacked = Join-Path $work "unpacked"
        Expand-Archive -LiteralPath $Archive -DestinationPath $unpacked
        $tree = ""
        $candidates = @($unpacked) + @(Get-ChildItem -LiteralPath $unpacked -Directory | ForEach-Object { $_.FullName })
        foreach ($candidate in $candidates) {
            if (Test-Path -LiteralPath (Join-Path $candidate "bin\legion.exe") -PathType Leaf) {
                $tree = $candidate
                break
            }
        }
        if (-not $tree) {
            Fail "$Archive holds no Legion release (no bin\legion.exe)"
        }
    }
    else {
        if (-not (Test-Path -LiteralPath (Join-Path $FromSource "cmd\xtask\main.go") -PathType Leaf)) {
            Fail "$FromSource is not a checkout of the Legion repository"
        }
        if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
            Fail "go is not installed; -FromSource builds the release with it"
        }
        $tree = Join-Path $work "current"
        Write-Output "install.ps1: building the release from $FromSource"
        Push-Location -LiteralPath $FromSource
        try {
            $ErrorActionPreference = "Continue"
            $env:CGO_ENABLED = "0"
            & go run ./cmd/xtask build-binaries *> (Join-Path $work "build.log")
            if ($LASTEXITCODE -ne 0) {
                Get-Content -LiteralPath (Join-Path $work "build.log") -Tail 20 | ForEach-Object { [Console]::Error.WriteLine($_) }
                Fail "the build failed"
            }
            & go run ./cmd/xtask assemble-native-release --out $tree *> (Join-Path $work "assemble.log")
            if ($LASTEXITCODE -ne 0) {
                Get-Content -LiteralPath (Join-Path $work "assemble.log") -Tail 20 | ForEach-Object { [Console]::Error.WriteLine($_) }
                Fail "the release could not be assembled"
            }
        }
        finally {
            $ErrorActionPreference = "Stop"
            Pop-Location
        }
    }

    $legion = Join-Path $tree "bin\legion.exe"
    $arguments = @("update", "--from", $tree)
    if ($Root) { $arguments += @("--root", $Root) }
    if ($NoHosts) { $arguments += "--no-hosts" }

    & $legion @arguments
    if ($LASTEXITCODE -ne 0) {
        Fail "this release cannot be installed here. Nothing was changed."
    }
    if (-not $NonInteractive) {
        $answer = Read-Host "Install this release? [y/N]"
        if ($answer -notin @("y", "Y", "yes", "YES")) {
            Fail "not installed"
        }
    }
    & $legion @arguments --confirm
    if ($LASTEXITCODE -ne 0) {
        Fail "the install failed; the output above says what was restored"
    }
    Write-Output "install.ps1: installed. Start a new harness session to load it."
}
finally {
    Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
}
exit $code
